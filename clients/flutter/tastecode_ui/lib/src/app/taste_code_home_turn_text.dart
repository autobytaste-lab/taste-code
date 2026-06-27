// Extracted from taste_code_home.dart to keep home state maintainable.
part of '../tastecode_ui.dart';

extension _TasteCodeHomeTurnText on _TasteCodeHomeState {
  /// Strips all known tool call markup formats from text that can leak into
  /// the chat conversation display.
  ///
  /// This is the generic, parser-agnostic stripper. It handles:
  ///   - <tool_call>...</tool_call>                            (vLLM XML wrappers)
  ///   - function=NAME><parameter=K>...</parameter>            (orphaned vLLM fragments)
  ///   - <function=NAME>...</function>                         (qwen3xml inline)
  ///   - <invoke name="NAME"><parameter name="K">V</parameter>...</invoke> (hermes)
  ///   - <invoke name="NAME">...</invoke>                      (hermes short)
  ///   - [TOOL_CALLS][{"name":"NAME","arguments":{...}}]       (mistral)
  ///   - <tool_code>...</tool_code>                            (legacy)
  String _stripToolCallMarkupGeneric(String text) {
    if (text.isEmpty) return text;

    // Layer 0: <tool_call>...</tool_call> wrappers. This must run before the
    // inner XML/JSON formats so empty wrappers are not left visible.
    text = text.replaceAll(
        RegExp(r'<tool_call>.*?(?:</tool_call>|$)', dotAll: true), '');

    // Layer 1: orphaned or complete <function=...>...</function> fragments.
    // vLLM streams can fail after the opening tag was already consumed by a
    // previous chunk, leaving visible text like function=bash><parameter=...
    text = text.replaceAll(
        RegExp(
            r'(?:<function=[^>]+>.*?</function>|function=[^>]+>.*?(?:(?:</function>(?:</tool_call>)?)|</tool_call>|$)\s*)',
            dotAll: true),
        '');

    // Layer 1b: orphaned parameter fragments when the stream starts even later.
    text = text.replaceAll(
        RegExp(
            r'(?:<parameter=[^>]+>.*?</parameter>|parameter=[^>]+>.*?(?:(?:</parameter>(?:</function>)?(?:</tool_call>)?)|(?:</function>(?:</tool_call>)?)|</tool_call>|$)\s*)',
            dotAll: true),
        '');

    // Layer 2: <invoke name="...">...</invoke> (hermes format)
    text = text.replaceAll(
        RegExp(r'<invoke\s+name="[^"]*">.*?</invoke>', dotAll: true), '');

    // Layer 3: [TOOL_CALLS][...] (mistral format)
    text = text.replaceAll(RegExp(r'\[TOOL_CALLS\]\[.*?\]', dotAll: true), '');

    // Layer 4: <tool_code>...</tool_code> (legacy)
    text = text.replaceAll(
        RegExp(r'<tool_code>.*?</tool_code>', dotAll: true), '');

    // Layer 5: dangling close tags from partial stream chunks.
    text = text.replaceAll(
        RegExp(r'</(?:parameter|function|tool_call)>', dotAll: true), '');

    return text;
  }

  /// Normalises raw assistant text for user-facing display.
  ///
  /// [toolCallParser] is the active tool call parser kind (e.g. "qwen3xml",
  /// "hermes", "mistral", "openai", "anthropic"). When known, parser-specific
  /// optimisations can be applied. The generic fallback strips all known formats.
  ///
  /// Currently uses the generic multi-format stripper as the common path.
  /// Parser-specific branches can be added per-format as formats proliferate.
  String _normaliseAssistantTextForDisplay(String text,
      {String toolCallParser = ''}) {
    var result = text;

    // Strip trailing whitespace/newlines that always create visual gaps.
    result = result.trimRight();
    if (result.isEmpty) return result;

    // Always apply the generic multi-format stripper as the fallback.
    result = _stripToolCallMarkupGeneric(result);
    result = result.trimRight();

    // Parser-specific optimisations can be added here in the future:
    //   if (toolCallParser == 'hermes') { ... }
    //   if (toolCallParser == 'mistral') { ... }

    return result;
  }

  void _queueAssistantText(ChatConversation chat, String text) {
    if (text.isEmpty) {
      return;
    }
    text = _normaliseAssistantTextForDisplay(text,
        toolCallParser: chat.modelRoute.toolCallParser);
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
    if (buffer.isEmpty) {
      _pendingAssistantTextFirstWriteAt[chat.id] = DateTime.now();
    }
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

  void _flushPendingAssistantText({
    ChatConversation? chat,
    bool activeTurnOnly = false,
    bool force = false,
  }) {
    if (_pendingAssistantText.isEmpty) {
      _streamTextFlushTimer?.cancel();
      _streamTextFlushTimer = null;
      return;
    }
    _streamTextFlushTimer?.cancel();
    _streamTextFlushTimer = null;
    final targetChatID = chat?.id;
    final entries = <MapEntry<String, String>>[];
    var skippedNonTarget = false;
    for (final entry in _pendingAssistantText.entries.toList()) {
      if (targetChatID != null && entry.key != targetChatID) {
        skippedNonTarget = true;
        continue;
      }
      final text = entry.value.toString();
      if (text.isEmpty) {
        _pendingAssistantText.remove(entry.key);
        _pendingAssistantTextFirstWriteAt.remove(entry.key);
        continue;
      }
      final split = assistantStreamingTextBufferSplit(text, force: force);
      if (split.releasableText.isEmpty) {
        // If held text has been waiting longer than the force-flush
        // timeout, release it immediately even without a sentence
        // boundary so the turn doesn't appear stuck.  This is
        // especially important for local LLM providers that stream
        // slowly or produce tokens in patterns that delay
        // sentence-boundary detection.
        final firstWriteAt = _pendingAssistantTextFirstWriteAt[entry.key];
        final heldDuration = firstWriteAt != null
            ? DateTime.now().difference(firstWriteAt)
            : Duration.zero;
        if (heldDuration > _TasteCodeHomeState._heldTextForceFlushTimeout) {
          final forced = assistantStreamingTextBufferSplit(text, force: true);
          entries.add(MapEntry(entry.key, forced.releasableText));
          _pendingAssistantText.remove(entry.key);
          _pendingAssistantTextFirstWriteAt.remove(entry.key);
        }
        continue;
      }
      entries.add(MapEntry(entry.key, split.releasableText));
      if (split.heldText.isEmpty) {
        _pendingAssistantText.remove(entry.key);
        _pendingAssistantTextFirstWriteAt.remove(entry.key);
      } else {
        _pendingAssistantText[entry.key] = StringBuffer()
          ..write(split.heldText);
      }
    }
    if (entries.isEmpty) {
      final hasHeldText =
          _pendingAssistantText.values.any((buf) => buf.isNotEmpty);
      if (skippedNonTarget || hasHeldText) {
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
      ChatPerformanceGovernorDecision? lastDecision;
      for (final entry in activeEntries) {
        _ensureAssistantForChat(entry.key).appendText(entry.value);
        lastDecision = _chatPerformanceGovernor.evaluate(
          _chatPerformanceSnapshotFor(entry.key),
          eventKind: ChatPerformanceEventKind.text,
          chatActive: true,
          userNearBottom: _isScrollNearBottom(),
        );
        shouldScrollActive =
            lastDecision.scrollAction != ChatPerformanceScrollAction.none;
      }
      if (activeEntries.isNotEmpty) {
        _chatPerformanceProbe.recordStreamTextFlush(
          _chatPerformanceSnapshotFor(activeEntries.last.key),
          active: true,
          chatId: activeEntries.last.key.id,
        );
      }
      final notifyActiveTurn =
          activeTurnOnly || (lastDecision?.notifyActiveTurn ?? false);
      if (notifyActiveTurn) {
        for (final entry in activeEntries) {
          _notifyActiveTurnChanged(entry.key);
        }
      } else if (lastDecision?.notifyActiveConversation ?? true) {
        _notifyActiveConversationChanged();
      }
    }
    if (shouldScrollActive) {
      _scrollToBottomForStreamingOutput();
    }
    final hasHeldTextRemaining =
        _pendingAssistantText.values.any((buf) => buf.isNotEmpty);
    if (skippedNonTarget || hasHeldTextRemaining) {
      _scheduleAssistantTextFlush();
    }
  }

  void _flushPendingAssistantTextForTerminal(ChatConversation chat) {
    if (!_pendingAssistantText.containsKey(chat.id)) {
      return;
    }
    _flushPendingAssistantText(
      chat: chat,
      activeTurnOnly: false,
      force: true,
    );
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
    // When not busy and no active assistant, look for an existing completed
    // assistant message at the end of the list instead of always creating a
    // new one. This prevents duplicate empty assistant messages from appearing
    // when background events (e.g., workforce updates) arrive after a turn ends.
    if (chat.messages.isNotEmpty) {
      final last = chat.messages.last;
      if (last.role == MessageRole.assistant && last.turnDone) {
        return last;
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
    final assistant = chat.activeAssistant;
    assistant?.markTurnDone(at);
    _finishRunningToolsForChat(chat);
    if (assistant != null && identical(chat.activeAssistant, assistant)) {
      chat.activeAssistant = null;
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
    _chatPerformanceProbe.recordScrollToBottom(
      immediate: immediate,
      scheduledAlready: false,
      throttled: false,
    );

    if (!_conversationAutoScrollAttached && !_isScrollNearBottom()) {
      _chatPerformanceProbe.recordScrollToBottom(
        immediate: immediate,
        scheduledAlready: true,
        throttled: true,
      );
      return;
    }
    _scheduleScrollToBottom(immediate: immediate);
  }

  void _jumpToLatestMessage() {
    _conversationAutoScrollAttached = true;
    if (_showScrollToBottomButton && mounted) {
      _setHomeState(() {
        _showScrollToBottomButton = false;
      });
    }
    _scheduleScrollToBottom(immediate: false);
  }

  void _scheduleScrollToBottom({required bool immediate}) {
    if (!_scrollController.hasClients) {
      return;
    }
    if (_scrollToBottomScheduled && !immediate) {
      _chatPerformanceProbe.recordScrollToBottom(
        immediate: false,
        scheduledAlready: true,
        throttled: false,
      );
      return;
    }
    _scrollToBottomScheduled = true;
    WidgetsBinding.instance.addPostFrameCallback((_) {
      _scrollToBottomScheduled = false;
      if (!mounted || !_scrollController.hasClients) {
        return;
      }
      final target = _scrollController.position.maxScrollExtent;
      if (immediate) {
        _scrollController.jumpTo(target);
        _syncConversationScrollIntent();
        return;
      }
      unawaited(_scrollController
          .animateTo(
            target,
            duration: const Duration(milliseconds: 220),
            curve: Curves.easeOutCubic,
          )
          .then((_) => _syncConversationScrollIntent())
          .catchError((_) => null));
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

  void _handleConversationScroll() {
    _syncConversationScrollIntent();
  }

  void _syncConversationScrollIntent() {
    if (!_scrollController.hasClients || !mounted) {
      return;
    }
    final nearBottom = _isScrollNearBottom();
    final showJumpButton = !nearBottom && _messages.isNotEmpty;
    if (nearBottom) {
      _conversationAutoScrollAttached = true;
    } else if (_scrollController.position.userScrollDirection !=
        ScrollDirection.idle) {
      _conversationAutoScrollAttached = false;
    }
    if (_showScrollToBottomButton != showJumpButton) {
      _setHomeState(() {
        _showScrollToBottomButton = showJumpButton;
      });
    }
  }
}
