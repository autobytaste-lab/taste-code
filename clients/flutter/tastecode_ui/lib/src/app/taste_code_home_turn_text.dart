// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Extracted from taste_code_home.dart to keep home state maintainable.
part of '../tastecode_ui.dart';

extension _TasteCodeHomeTurnText on _TasteCodeHomeState {
  void _queueAssistantText(
    ChatConversation chat,
    String text, {
    DateTime? receivedAt,
  }) {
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
      _queueInactiveAssistantText(chat, text, receivedAt: receivedAt);
      return;
    }
    final chatId = canonicalChatHistoryId(chat.id);
    if (chatId.isEmpty) {
      return;
    }
    final buffer = _pendingAssistantText.putIfAbsent(
      chatId,
      () => StringBuffer(),
    );
    if (buffer.isEmpty) {
      _pendingAssistantTextFirstWriteAt[chatId] = receivedAt ?? DateTime.now();
    }
    buffer.write(text);
    // Enforce total size cap across all pending buffers to prevent unbounded
    // growth from stuck/orphaned streams.
    _enforcePendingTextSizeCap();
    _scheduleAssistantTextFlush();
  }

  /// Ensures the combined [_pendingAssistantText] buffers stay under the
  /// configured size limit. When exceeded, truncates the oldest non-active
  /// buffers first, then the active one.
  void _enforcePendingTextSizeCap() {
    int totalSize = 0;
    for (final buf in _pendingAssistantText.values) {
      totalSize += buf.length;
    }
    const limit = _TasteCodeHomeState._pendingAssistantTextSizeLimit;
    if (totalSize <= limit) {
      return;
    }
    final activeId = canonicalChatHistoryId(_activeChatId);
    // Truncate in-place rather than rebuilding maps to minimize allocations.
    final entries = _pendingAssistantText.entries.toList();
    for (var i = 0; i < entries.length && totalSize > limit; i++) {
      final entry = entries[i];
      final chatId = entry.key;
      if (chatId == activeId) continue; // Never truncate active stream.
      final buf = entry.value;
      final keep = buf.length ~/ 2; // Keep half to preserve some context.
      if (keep > 0) {
        _pendingAssistantText[chatId] =
            StringBuffer(buf.toString().substring(keep));
        totalSize -= keep;
      } else {
        _pendingAssistantText.remove(chatId);
        _pendingAssistantTextFirstWriteAt.remove(chatId);
        _streamTextBatcher.cancel();
        totalSize = 0;
      }
    }
  }

  void _scheduleAssistantTextFlush() {
    _streamTextBatcher.schedule(
      _assistantTextFlushDelay(),
      _flushPendingAssistantText,
    );
  }

  void _queueInactiveAssistantText(
    ChatConversation chat,
    String text, {
    DateTime? receivedAt,
  }) {
    final chatId = canonicalChatHistoryId(chat.id);
    if (chatId.isEmpty) {
      return;
    }
    final buffer = _pendingInactiveAssistantText.putIfAbsent(
      chatId,
      () => StringBuffer(),
    );
    if (buffer.isEmpty) {
      _pendingInactiveAssistantTextFirstWriteAt[chatId] =
          receivedAt ?? DateTime.now();
    }
    buffer.write(text);
    _scheduleInactiveAssistantTextFlush();
  }

  void _scheduleInactiveAssistantTextFlush() {
    _inactiveAssistantTextFlushTimer ??= Timer(
      const Duration(milliseconds: 350),
      () {
        _inactiveAssistantTextFlushTimer = null;
        _flushInactiveAssistantText();
      },
    );
  }

  void _flushInactiveAssistantText(
      {ChatConversation? chat, bool force = false}) {
    if (_pendingInactiveAssistantText.isEmpty) {
      _inactiveAssistantTextFlushTimer?.cancel();
      _inactiveAssistantTextFlushTimer = null;
      return;
    }
    final targetChatId = chat == null ? null : canonicalChatHistoryId(chat.id);
    final entries = <_PendingAssistantTextFlush>[];
    var skippedNonTarget = false;
    for (final entry in _pendingInactiveAssistantText.entries.toList()) {
      if (targetChatId != null && entry.key != targetChatId) {
        skippedNonTarget = true;
        continue;
      }
      final text = entry.value.toString();
      if (text.isEmpty) {
        _pendingInactiveAssistantText.remove(entry.key);
        _pendingInactiveAssistantTextFirstWriteAt.remove(entry.key);
        continue;
      }
      final split = assistantStreamingTextBufferSplit(text, force: force);
      var releasable = split.releasableText;
      if (releasable.isEmpty) {
        final firstWriteAt =
            _pendingInactiveAssistantTextFirstWriteAt[entry.key];
        final heldDuration = firstWriteAt != null
            ? DateTime.now().difference(firstWriteAt)
            : Duration.zero;
        if (heldDuration > const Duration(milliseconds: 900)) {
          final forced = assistantStreamingTextBufferSplit(text, force: true);
          releasable = forced.releasableText;
        } else {
          continue;
        }
      }
      final firstWriteAt = _pendingInactiveAssistantTextFirstWriteAt[entry.key];
      entries.add(_PendingAssistantTextFlush(
        chatId: entry.key,
        text: releasable,
        receivedAt: firstWriteAt,
      ));
      if (split.heldText.isEmpty || force || releasable.length >= text.length) {
        _pendingInactiveAssistantText.remove(entry.key);
        _pendingInactiveAssistantTextFirstWriteAt.remove(entry.key);
      } else {
        _pendingInactiveAssistantText[entry.key] = StringBuffer()
          ..write(split.heldText);
      }
    }
    for (final entry in entries) {
      final target = _chatByIdAnyScope(entry.chatId);
      if (target == null || _chatIsActive(target)) {
        continue;
      }
      _appendInactiveAssistantText(
        target,
        entry.text,
        receivedAt: entry.receivedAt,
      );
      _chatPerformanceProbe.recordStreamTextFlush(
        _chatPerformanceSnapshotFor(target),
        active: false,
        chatId: target.id,
      );
    }
    final hasHeldText =
        _pendingInactiveAssistantText.values.any((buf) => buf.isNotEmpty);
    if (skippedNonTarget || hasHeldText) {
      _scheduleInactiveAssistantTextFlush();
    }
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
    if (_runningChatSwitchThrottleActive(activeChat.id)) {
      return const Duration(milliseconds: 180);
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
      _streamTextBatcher.cancel();
      return;
    }
    _streamTextBatcher.cancel();
    final targetChatID = chat == null ? null : canonicalChatHistoryId(chat.id);
    final entries = <_PendingAssistantTextFlush>[];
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
          entries.add(_PendingAssistantTextFlush(
            chatId: entry.key,
            text: forced.releasableText,
            receivedAt: firstWriteAt,
          ));
          _pendingAssistantText.remove(entry.key);
          _pendingAssistantTextFirstWriteAt.remove(entry.key);
        }
        continue;
      }
      final firstWriteAt = _pendingAssistantTextFirstWriteAt[entry.key];
      entries.add(_PendingAssistantTextFlush(
        chatId: entry.key,
        text: split.releasableText,
        receivedAt: firstWriteAt,
      ));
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
    final activeEntries = <_ActiveAssistantTextFlush>[];
    for (final entry in entries) {
      final target = _chatByIdAnyScope(entry.chatId);
      if (target == null) {
        continue;
      }
      if (_chatIsActive(target)) {
        activeEntries.add(_ActiveAssistantTextFlush(
          chat: target,
          text: entry.text,
          receivedAt: entry.receivedAt,
        ));
      } else {
        _appendInactiveAssistantText(
          target,
          entry.text,
          receivedAt: entry.receivedAt,
        );
      }
    }
    if (activeEntries.isNotEmpty) {
      ChatPerformanceGovernorDecision? lastDecision;
      var anyVisibleTextChanged = false;
      for (final entry in activeEntries) {
        final assistant = _ensureAssistantForChat(
          entry.chat,
          startedAt: entry.receivedAt,
        );
        final visibleTextChanged = assistant.appendLiveTextPreviewBounded(
          entry.text,
          receivedAt: entry.receivedAt,
          forcePreviewRefresh: force,
        );
        anyVisibleTextChanged = anyVisibleTextChanged || visibleTextChanged;
        _recordConversationOrderTrace(
          chat: entry.chat,
          phase: 'active-running-text-flush',
          note: 'flushedChars=${entry.text.length}',
        );
        _recordRunningVsHydratedConversationTrace(
          chat: entry.chat,
          phase: 'active-running-text-flush',
        );
        lastDecision = _chatPerformanceGovernor.evaluate(
          _chatPerformanceSnapshotFor(entry.chat),
          eventKind: ChatPerformanceEventKind.text,
          chatActive: true,
          userNearBottom: _isScrollNearBottom(),
        );
        shouldScrollActive = anyVisibleTextChanged &&
            lastDecision.scrollAction != ChatPerformanceScrollAction.none;
      }
      if (activeEntries.isNotEmpty) {
        _chatPerformanceProbe.recordStreamTextFlush(
          _chatPerformanceSnapshotFor(activeEntries.last.chat),
          active: true,
          chatId: activeEntries.last.chat.id,
        );
      }
      final notifyActiveTurn = anyVisibleTextChanged &&
          (activeTurnOnly || (lastDecision?.notifyActiveTurn ?? false));
      if (notifyActiveTurn) {
        for (final entry in activeEntries) {
          _queueNotification('activeTurn', chat: entry.chat);
        }
      } else if (anyVisibleTextChanged &&
          (lastDecision?.notifyActiveConversation ?? true)) {
        final activeChat =
            activeEntries.isEmpty ? null : activeEntries.last.chat;
        _queueNotification('activeConversation', chat: activeChat);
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
    final chatId = canonicalChatHistoryId(chat.id);
    if (!_pendingAssistantText.containsKey(chatId)) {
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
    final chat = _chatContainingAsk(ask) ?? _activeChat;
    _setHomeState(() {
      _status = 'answering';
    });
    try {
      await _api.answerAsk(ask.id, trimmed);
      if (!mounted) {
        return;
      }
      _setHomeState(() {
        _pluginsPageVisible = false;
        _providerManagerPageVisible = false;
        _settingsPageVisible = false;
        ask.answer = trimmed;
        ask.answered = true;
        ask.error = null;
        chat.status = chat.busy ? 'running' : 'ready';
        _status = chat.status;
      });
      _upsertSummaryForChat(chat);
      _queueNotification('conversationSummaries');
      if (_chatIsActive(chat)) {
        _queueNotification('activeTurn', chat: chat);
        _queueNotification('activeConversation', chat: chat);
        _scrollToBottomIfActive(chat);
      }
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

  ChatConversation? _chatContainingAsk(RuntimeAsk ask) {
    for (final chat in _chats) {
      for (final message in chat.messages) {
        if (message.asks.any((item) => identical(item, ask))) {
          return chat;
        }
      }
    }
    final askId = ask.id.trim();
    if (askId.isEmpty) {
      return null;
    }
    for (final chat in _chats) {
      for (final message in chat.messages) {
        if (message.asks.any((item) => item.id.trim() == askId)) {
          return chat;
        }
      }
    }
    return null;
  }

  ChatMessage _ensureAssistantForChat(
    ChatConversation chat, {
    DateTime? startedAt,
  }) {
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

    DateTime? latestUserStartedAt;
    for (final message in chat.messages.reversed) {
      if (message.role == MessageRole.user) {
        latestUserStartedAt = message.startedAt;
        break;
      }
    }
    var assistantStartedAt = startedAt;
    if (assistantStartedAt != null &&
        latestUserStartedAt != null &&
        assistantStartedAt.isBefore(latestUserStartedAt)) {
      assistantStartedAt =
          latestUserStartedAt.add(const Duration(milliseconds: 1));
    }

    final assistant = ChatMessage.assistant(
      '',
      turnDone: !chat.busy,
      conversationDisplayMode: _currentConversationDisplayMode(),
      startedAt: assistantStartedAt,
    );
    chat.activeAssistant = assistant;
    insertChatMessageInDisplayOrder(chat.messages, assistant);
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
    final activeActivity = workforce.activeAgents
        .map((agent) => agent.displayActivity.trim())
        .firstWhere((activity) => activity.isNotEmpty, orElse: () => '');
    if (activeActivity.isNotEmpty && workforce.hasActiveAgents) {
      chat.status = previewText(activeActivity, max: 96);
      return;
    }
    chat.status = workforce.hasActiveAgents
        ? 'workforce $count active'
        : 'workforce $count done';
  }

  void _upsertToolFeedForChat(ChatConversation chat, RuntimeTool tool) {
    final before = _toolTraceSnapshot(chat, tool);
    var index = chat.toolFeed.indexWhere((item) => item.key == tool.key);
    if (index < 0 && tool.id.trim().isNotEmpty) {
      index = chat.toolFeed.indexWhere(
        (item) => item.id.trim().isEmpty && item.name == tool.name,
      );
    }
    if (index < 0) {
      index = chat.toolFeed.indexWhere(
        (item) =>
            diagnosticsToolTraceMatches(tool, item, candidateKey: item.key),
      );
    }
    if (index >= 0) {
      chat.toolFeed[index] = mergeRuntimeTool(chat.toolFeed[index], tool);
      _recordToolTrace(
        chat: chat,
        tool: chat.toolFeed[index],
        phase: 'feed:update',
        before: before,
        note: 'index=$index',
      );
      return;
    }
    chat.toolFeed.insert(0, tool);
    if (chat.toolFeed.length > 30) {
      chat.toolFeed.removeLast();
    }
    _recordToolTrace(
      chat: chat,
      tool: tool,
      phase: 'feed:insert',
      before: before,
      note: 'index=0',
    );
  }

  ChatMessage _upsertAssistantToolWithDiagnostics(
    ChatConversation chat,
    RuntimeTool tool, {
    RuntimeEvent? event,
    required String phase,
  }) {
    final eventCreatedAt = event?.createdAt ?? tool.createdAt ?? DateTime.now();
    final timestampedTool = tool.createdAt == null
        ? tool.copyWith(createdAt: eventCreatedAt)
        : tool;
    final assistant = _ensureAssistantForChat(
      chat,
      startedAt: eventCreatedAt,
    );
    final before =
        _toolTraceSnapshot(chat, timestampedTool, assistant: assistant);
    assistant.upsertTool(timestampedTool, receivedAt: eventCreatedAt);
    _recordToolTrace(
      chat: chat,
      tool: timestampedTool,
      event: event,
      phase: phase,
      assistant: assistant,
      before: before,
    );
    return assistant;
  }

  void _recordRawToolEventTrace(
    ChatConversation chat,
    RuntimeTool tool,
    RuntimeEvent event, {
    required String phase,
  }) {
    _recordToolTrace(
      chat: chat,
      tool: tool,
      event: event,
      phase: phase,
      note: 'raw',
    );
  }

  void _recordToolTrace({
    required ChatConversation chat,
    required RuntimeTool tool,
    required String phase,
    RuntimeEvent? event,
    ChatMessage? assistant,
    _ToolTraceSnapshot? before,
    String note = '',
  }) {
    final after = _toolTraceSnapshot(chat, tool, assistant: assistant);
    final duplicateSuspected = after.matchingDisplayToolCount > 1 ||
        after.matchingFeedToolCount > 1 ||
        (before != null &&
            before.matchingDisplayToolCount > 0 &&
            after.matchingDisplayToolCount > before.matchingDisplayToolCount &&
            tool.id.trim().isNotEmpty) ||
        (before != null &&
            before.matchingFeedToolCount > 0 &&
            after.matchingFeedToolCount > before.matchingFeedToolCount &&
            tool.id.trim().isNotEmpty);
    _diagnosticsProbe.recordToolTrace(
      seq: event?.seq ?? 0,
      phase: phase,
      chatId: chat.id,
      active: _chatIsActive(chat),
      tool: tool,
      displayToolCount: after.displayToolCount,
      matchingDisplayToolCount: after.matchingDisplayToolCount,
      feedToolCount: after.feedToolCount,
      matchingFeedToolCount: after.matchingFeedToolCount,
      duplicateSuspected: duplicateSuspected,
      note: note,
    );
    final duplicate = duplicateSuspected ? ' duplicate=true' : '';
    final fingerprint = diagnosticsToolInputFingerprint(tool);
    unawaited(_writeUiLogTrace(
      'tool-trace phase=$phase seq=${event?.seq ?? 0} chat=${chat.id} '
      'active=${_chatIsActive(chat)} key=${tool.key} id=${tool.id} fp=$fingerprint '
      'name=${tool.name} running=${tool.running} input=${tool.input.length} '
      'output=${tool.output.length} display=${after.matchingDisplayToolCount}/${after.displayToolCount} '
      'feed=${after.matchingFeedToolCount}/${after.feedToolCount}$duplicate'
      '${note.isEmpty ? '' : ' note=$note'}',
    ));
  }

  /// Emits a structured `message-trace` line to the UI log file (~/.tastecode/ui/logs.log),
  /// mirroring the existing `tool-trace` format. Carries the backend message id/seq (when known),
  /// the chat id, role, and a free-form phase so the full message display pipeline is observable
  /// end-to-end alongside tool traces.
  void _recordMessageTrace({
    required ChatConversation chat,
    required String phase,
    ChatMessage? message,
    RuntimeEvent? event,
    String note = '',
  }) {
    final msg = message;
    unawaited(_writeUiLogTrace(
      'message-trace phase=$phase '
      'seq=${msg?.seq ?? event?.seq ?? 0} '
      'chat=${chat.id} '
      'active=${_chatIsActive(chat)} '
      'role=${msg?.role.name ?? 'unknown'} '
      'id=${msg?.id ?? ''} '
      'eventSeq=${event?.seq ?? 0} '
      'turnDone=${msg?.turnDone ?? false} '
      'textChars=${msg?.text.length ?? 0} '
      'toolCount=${msg?.tools.length ?? 0}'
      '${note.isEmpty ? '' : ' note=$note'}',
    ));
  }

  void _recordConversationOrderTrace({
    required ChatConversation chat,
    required String phase,
    RuntimeEvent? event,
    String note = '',
  }) {
    final activeId = canonicalChatHistoryId(chat.id);
    final pendingChars = _pendingAssistantText[activeId]?.length ?? 0;
    final activeAssistant = chat.activeAssistant;
    final order = chatMessageOrderSummary(chat.messages);
    unawaited(_writeUiLogTrace(
      'message-trace phase=$phase '
      'chat=${chat.id} active=${_chatIsActive(chat)} '
      'busy=${chat.busy} status=${chat.status.replaceAll(' ', '_')} '
      'eventType=${event?.type ?? ''} eventSeq=${event?.seq ?? 0} '
      'activeAssistant=${activeAssistant != null} '
      'activeAssistantInMessages=${activeAssistant == null ? false : chat.messages.contains(activeAssistant)} '
      'activeAssistantChars=${activeAssistant?.text.length ?? 0} '
      'pendingChars=$pendingChars '
      '$order trace=${chatMessageOrderTrace(chat.messages)}'
      '${note.isEmpty ? '' : ' note=$note'}',
    ));
  }

  void _recordRunningVsHydratedConversationTrace({
    required ChatConversation chat,
    required String phase,
    RuntimeEvent? event,
  }) {
    final activeId = canonicalChatHistoryId(chat.id);
    final hydrated = _conversationStore.detailFor(activeId)?.chat ??
        (activeId == chat.id
            ? null
            : _conversationStore.detailFor(chat.id)?.chat);
    if (hydrated == null) {
      unawaited(_writeUiLogTrace(
        'message-trace phase=$phase.compare chat=${chat.id} '
        'hydrated=false runningCount=${chat.messages.length} '
        'running=${chatMessageOrderSummary(chat.messages)}',
      ));
      return;
    }
    final runningOrder = chatMessageOrderSummary(chat.messages);
    final hydratedOrder = chatMessageOrderSummary(hydrated.messages);
    final sameCount = chat.messages.length == hydrated.messages.length;
    final sameTrace = chatMessageOrderTrace(chat.messages) ==
        chatMessageOrderTrace(hydrated.messages);
    unawaited(_writeUiLogTrace(
      'message-trace phase=$phase.compare chat=${chat.id} hydrated=true '
      'eventType=${event?.type ?? ''} eventSeq=${event?.seq ?? 0} '
      'sameCount=$sameCount sameTrace=$sameTrace '
      'running={$runningOrder} hydrated={$hydratedOrder} '
      'runningTrace=${chatMessageOrderTrace(chat.messages)} '
      'hydratedTrace=${chatMessageOrderTrace(hydrated.messages)}',
    ));
  }

  _ToolTraceSnapshot _toolTraceSnapshot(
    ChatConversation chat,
    RuntimeTool tool, {
    ChatMessage? assistant,
  }) {
    final displayElements =
        assistant?.displayElements ?? const <ConversationElement>[];
    var displayToolCount = 0;
    var matchingDisplayToolCount = 0;
    for (final element in displayElements) {
      if (element.kind != ConversationElementKind.tool) {
        continue;
      }
      displayToolCount += 1;
      final elementTool = element.tool;
      if (elementTool != null &&
          diagnosticsToolTraceMatches(
            tool,
            elementTool,
            candidateKey: element.toolKey,
          )) {
        matchingDisplayToolCount += 1;
      }
    }
    var matchingFeedToolCount = 0;
    for (final item in chat.toolFeed) {
      if (diagnosticsToolTraceMatches(tool, item, candidateKey: item.key)) {
        matchingFeedToolCount += 1;
      }
    }
    return _ToolTraceSnapshot(
      displayToolCount: displayToolCount,
      matchingDisplayToolCount: matchingDisplayToolCount,
      feedToolCount: chat.toolFeed.length,
      matchingFeedToolCount: matchingFeedToolCount,
    );
  }

  void _finishRunningToolsForChat(ChatConversation chat) {
    final activeAssistant = chat.activeAssistant;
    activeAssistant?.finishRunningTools();
    // Some provider paths (notably vLLM/materialized assistant views) can clear
    // activeAssistant as soon as the turn completes while the completed
    // assistant message remains in chat.messages. Finish any retained running
    // tool rows there too so a late rebuild cannot keep showing an old spinner.
    for (final message in chat.messages) {
      if (!identical(message, activeAssistant) &&
          message.role == MessageRole.assistant &&
          message.turnDone) {
        message.finishRunningTools();
      }
    }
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
    chat.runningFromBackend = false;
    if (assistant != null && identical(chat.activeAssistant, assistant)) {
      chat.activeAssistant = null;
    }
    // A turn just finished: the active chat may now be a compaction candidate
    // and other inactive chats may have grown during the turn. Trim the oldest
    // bodies back under the cap. No-op when already under cap.
    _compactInactiveChats();
  }

  void _scrollToBottomIfActive(
    ChatConversation chat, {
    bool immediate = false,
  }) {
    if (_chatIsActive(chat)) {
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

  void _resetConversationScrollForSelectedChat({bool scrollToBottom = true}) {
    _scrollToBottomScheduled = false;
    // Sidebar selections should not force-follow a running background chat to
    // its latest prompt. Attach auto-scroll only when the caller explicitly
    // wants to follow the live tail (new outgoing turns, visibility restore,
    // or the user's explicit jump-to-latest action).
    _conversationAutoScrollAttached = scrollToBottom;
    if (_showScrollToBottomButton && mounted) {
      _setHomeState(() {
        _showScrollToBottomButton = false;
      });
    }
    if (scrollToBottom) {
      _scheduleScrollToBottom(immediate: true);
    } else {
      // For sidebar chat selection, scroll to top so the user can review the
      // conversation from the beginning instead of having a running background
      // chat automatically jump to the latest user prompt at the bottom.
      _scrollToTop(immediate: true);
    }
  }

  void _scrollToTop({bool immediate = false}) {
    _scrollToBottomScheduled = false;
    WidgetsBinding.instance.addPostFrameCallback((_) {
      _scrollToBottomScheduled = false;
      if (!mounted) {
        return;
      }
      if (!_scrollController.hasClients) {
        _scheduleScrollAttachRetry(
          () => _scrollToTop(immediate: immediate),
        );
        return;
      }
      _resetScrollAttachRetryState();
      if (immediate) {
        _scrollController.jumpTo(0);
        _syncConversationScrollIntent();
        return;
      }
      unawaited(_scrollController
          .animateTo(
            0,
            duration: const Duration(milliseconds: 220),
            curve: Curves.easeOutCubic,
          )
          .then((_) => _syncConversationScrollIntent())
          .catchError((_) => null));
    });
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
    if (_scrollToBottomScheduled) {
      _chatPerformanceProbe.recordScrollToBottom(
        immediate: immediate,
        scheduledAlready: true,
        throttled: false,
      );
      return;
    }
    _scrollToBottomScheduled = true;
    WidgetsBinding.instance.addPostFrameCallback((_) {
      _scrollToBottomScheduled = false;
      if (!mounted) {
        return;
      }
      if (!_scrollController.hasClients) {
        _scheduleScrollAttachRetry(
          () => _scheduleScrollToBottom(immediate: immediate),
        );
        return;
      }
      _resetScrollAttachRetryState();
      _scrollToLatestExtent(immediate: immediate);
      // Newly appended chat rows use entrance/size transitions, so the first
      // post-frame maxScrollExtent can still be stale. Re-check on the next
      // frame while auto-follow is attached so the submitted user prompt and
      // the freshly-created assistant row cannot settle below the visible
      // conversation viewport.
      WidgetsBinding.instance.addPostFrameCallback((_) {
        if (!mounted || !_scrollController.hasClients) {
          return;
        }
        if (!_conversationAutoScrollAttached && !_isScrollNearBottom()) {
          return;
        }
        _scrollToLatestExtent(immediate: true);
      });
    });
  }

  void _scheduleScrollAttachRetry(VoidCallback retry) {
    if (!mounted || _scrollController.hasClients) {
      return;
    }
    if (_scrollToBottomAttachRetryTimer?.isActive ?? false) {
      return;
    }
    if (_scrollToBottomAttachRetries >= 8) {
      _scrollToBottomAttachRetries = 0;
      _scrollToBottomScheduled = false;
      return;
    }
    _scrollToBottomAttachRetries += 1;
    _scrollToBottomAttachRetryTimer = Timer(
      Duration(milliseconds: 16 * _scrollToBottomAttachRetries),
      () {
        if (!mounted) {
          return;
        }
        retry();
      },
    );
  }

  void _resetScrollAttachRetryState() {
    _scrollToBottomAttachRetries = 0;
    _scrollToBottomAttachRetryTimer?.cancel();
    _scrollToBottomAttachRetryTimer = null;
  }

  void _scrollToLatestExtent({required bool immediate}) {
    if (!_scrollController.hasClients) {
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

class _PendingAssistantTextFlush {
  const _PendingAssistantTextFlush({
    required this.chatId,
    required this.text,
    required this.receivedAt,
  });

  final String chatId;
  final String text;
  final DateTime? receivedAt;
}

class _ActiveAssistantTextFlush {
  const _ActiveAssistantTextFlush({
    required this.chat,
    required this.text,
    required this.receivedAt,
  });

  final ChatConversation chat;
  final String text;
  final DateTime? receivedAt;
}

class _ToolTraceSnapshot {
  const _ToolTraceSnapshot({
    required this.displayToolCount,
    required this.matchingDisplayToolCount,
    required this.feedToolCount,
    required this.matchingFeedToolCount,
  });

  final int displayToolCount;
  final int matchingDisplayToolCount;
  final int feedToolCount;
  final int matchingFeedToolCount;
}
