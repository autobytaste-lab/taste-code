// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Extracted from taste_code_home.dart to keep home state maintainable.
part of '../tastecode_ui.dart';

extension _TasteCodeHomeTurnEvents on _TasteCodeHomeState {
  // Compare chat identity via canonicalChatHistoryId so a chat stored with a
  // suffix (e.g. "sess_abc.jsonl" or "sess_abc.rot-1") still matches the active
  // id ("sess_abc"). A raw == here misroutes live events to the inactive/summary
  // path, which rebuilds the conversation in the wrong format and drops messages.
  bool _chatIsActive(ChatConversation chat) =>
      chatIdsReferToSameActiveConversation(
        chatId: chat.id,
        activeChatId: _activeChatId,
      );

  bool _shouldBufferHydrationEvent(ChatConversation chat, RuntimeEvent event) {
    return _hydratingChatIds.contains(canonicalChatHistoryId(chat.id));
  }

  void _bufferHydrationEvent(ChatConversation chat, RuntimeEvent event) {
    final chatId = canonicalChatHistoryId(chat.id);
    if (chatId.isEmpty) {
      return;
    }
    final events = _hydrationBufferedEvents.putIfAbsent(
      chatId,
      () => <RuntimeEvent>[],
    );
    if (event.seq > 0 && events.any((existing) => existing.seq == event.seq)) {
      return;
    }
    events.add(event);
    _chatPerformanceProbe.recordHydrationBufferedEvent(
      chatId: chatId,
      eventType: event.type,
      seq: event.seq,
      bufferedCount: events.length,
    );
  }

  void _applyHydratingEventToSummary(
    ChatConversation chat,
    RuntimeEvent event,
  ) {
    if (event.type == 'text') {
      _applyBackgroundTextToSummary(chat, event.text);
      return;
    }
    final current = _summaryForChat(chat);
    final status = _hydratingSummaryStatusFor(chat, event);
    _conversationStore.upsertSummary(
      current.copyWith(
        status: status,
        running: _hydratingEventKeepsRunning(chat, event),
        waiting: event.type == 'ask' || chat.status == 'waiting',
        active: _chatIsActive(chat),
        hydrated: _conversationStore.detailFor(chat.id) != null,
        updatedAt: DateTime.now(),
      ),
    );
    _queueNotification('conversationSummaries');
  }

  String _hydratingSummaryStatusFor(ChatConversation chat, RuntimeEvent event) {
    switch (event.type) {
      case 'queued':
        return 'queued behind active turn';
      case 'start':
        return 'running';
      case 'reasoning':
        return 'reasoning';
      case 'tool':
        return 'using tools';
      case 'ask':
        return 'waiting';
      case 'done':
        return 'ready';
      case 'error':
        return 'error';
      case 'compaction':
        return 'compacting context; continuing';
      default:
        return chat.status.trim().isEmpty
            ? currentHydrationStatus
            : chat.status;
    }
  }

  bool _hydratingEventKeepsRunning(ChatConversation chat, RuntimeEvent event) {
    switch (event.type) {
      case 'done':
      case 'error':
      case 'stopped':
        return false;
      default:
        return chat.hasLiveWork || chat.busy || event.type != 'heartbeat';
    }
  }

  String get currentHydrationStatus => 'loading chat';

  void _replayBufferedHydrationEvents(
    ChatConversation chat, {
    required int loadedThroughSeq,
  }) {
    final chatId = canonicalChatHistoryId(chat.id);
    final events = _hydrationBufferedEvents.remove(chatId) ??
        (chatId == chat.id ? null : _hydrationBufferedEvents.remove(chat.id));
    if (events == null || events.isEmpty) {
      return;
    }
    events.sort((left, right) => left.seq.compareTo(right.seq));
    var replayed = 0;
    var skipped = 0;
    for (final event in events) {
      final seq = event.seq;
      if (seq > 0 && seq <= loadedThroughSeq) {
        skipped += 1;
        continue;
      }
      replayed += 1;
      _applyEventToChat(chat, event);
    }
    _chatPerformanceProbe.recordHydrationReplay(
      chatId: chatId.isEmpty ? chat.id : chatId,
      loadedThroughSeq: loadedThroughSeq,
      bufferedCount: events.length,
      replayedCount: replayed,
      skippedCount: skipped,
    );
  }

  void _applyBackgroundTextToSummary(ChatConversation chat, String text) {
    if (_conversationStore.summaryFor(chat.id) == null) {
      _upsertSummaryForChat(chat);
    }
    final before = _conversationStore.summaryFor(chat.id);
    _conversationStore.applyBackgroundText(
      chat.id,
      text,
      running: chat.hasLiveWork,
      waiting: chat.status == 'waiting',
      status: chat.status,
      active: _chatIsActive(chat),
      hydrated: _conversationStore.detailFor(chat.id) != null,
    );
    final after = _conversationStore.summaryFor(chat.id);
    if (before == null ||
        after == null ||
        conversationSummaryVisibleFieldsChanged(before, after)) {
      _queueNotification('conversationSummaries');
    }
  }

  void _appendInactiveAssistantText(
    ChatConversation chat,
    String text, {
    DateTime? receivedAt,
  }) {
    final hadSummary = _conversationStore.summaryFor(chat.id) != null;
    final retainText = _shouldRetainInactiveAssistantDetail(chat);
    if (retainText) {
      _ensureAssistantForChat(chat).appendText(text, receivedAt: receivedAt);
    } else {
      chat.inactiveStreamTextCompacted = true;
    }
    final retainedChars = retainText ? text.length : 0;
    _conversationStore.recordInactiveStreamTextRetention(
      receivedChars: text.length,
      retainedChars: retainedChars,
    );
    _chatPerformanceProbe.recordInactiveStreamTextRetention(
      receivedChars: text.length,
      retainedChars: retainedChars,
    );
    if (!hadSummary) {
      _upsertSummaryForChat(chat);
    }
    _applyBackgroundTextToSummary(chat, text);
  }

  bool _shouldRetainInactiveAssistantDetail(ChatConversation chat) {
    return shouldRetainInactiveAssistantDetail(
      chat,
      active: _chatIsActive(chat),
    );
  }

  RuntimeTool _inactiveToolForSummary(ChatConversation chat, RuntimeTool tool) {
    return runtimeToolForInactiveSummary(
      chat,
      tool,
      active: _chatIsActive(chat),
    );
  }

  void _applyFinalAssistantOutput(
    ChatConversation chat,
    ChatMessage assistant,
    String output,
  ) {
    if (assistant.liveTextPreviewCompacted) {
      assistant.restoreFullTextAfterLivePreviewCompaction();
    }
    if (chat.inactiveStreamTextCompacted && output.trim().isNotEmpty) {
      assistant.setText(output.trim());
      chat.inactiveStreamTextCompacted = false;
      return;
    }
    final outputToInsert = finalAssistantOutputToInsert(assistant, output);
    if (outputToInsert.trim().isNotEmpty) {
      assistant.insertTextBeforeToolsWhenEmpty(outputToInsert);
    }
  }

  void _upsertSummaryForChat(ChatConversation chat, {bool notify = false}) {
    _conversationStore.upsertIncrementalChatSummary(
      chat,
      active: _chatIsActive(chat),
      hydrated: _conversationStore.detailFor(chat.id) != null,
    );
    if (notify) {
      _queueNotification('conversationSummaries');
    }
  }

  ConversationSummary _summaryForChat(ChatConversation chat) {
    return _conversationStore.summaryFor(chat.id) ??
        ConversationSummary.fromChat(
          chat,
          active: _chatIsActive(chat),
        ).copyWith(hydrated: _conversationStore.detailFor(chat.id) != null);
  }

  void _mutateChatAndSummary(ChatConversation chat, VoidCallback mutate) {
    if (_chatIsActive(chat)) {
      // Turn-lifecycle mutations routed here can touch shell chrome (e.g. turn
      // start/done refreshes the status pill, provider/session fields). These
      // fire per-lifecycle rather than per-token, so keep them on the safe
      // setState path; the high-frequency per-event path is optimized separately.
      _bufferStreamEventState(
        () {
          mutate();
          _upsertSummaryForChat(chat);
          _persistRunningChatCache(chat);
          _queueNotification('conversationSummaries');
          _queueNotification('activeConversation', chat: chat);
        },
        affectsShellChrome: true,
      );
      return;
    }
    mutate();
    _upsertSummaryForChat(chat, notify: true);
    _persistRunningChatCache(chat);
  }

  String _appendContextOverLimitNoticeToChat(
    ChatConversation chat,
    RuntimeContext context,
  ) {
    final notice = formatRuntimeContextOverLimitNotice(context);
    if (notice.isEmpty || chat.contextOverLimitNoticeShown) {
      return '';
    }
    chat.contextOverLimitNoticeShown = true;
    _ensureAssistantForChat(chat).appendText('\n$notice\n');
    return notice;
  }

  bool _contextEventShouldApply(
    ChatConversation chat,
    RuntimeContext context,
  ) {
    final previous = chat.context;
    if (previous == null) {
      return true;
    }
    if (context.overLimit && !chat.contextOverLimitNoticeShown) {
      return true;
    }
    return runtimeContextDisplayChanged(previous, context);
  }

  void _applyInactiveEventToSummary(ChatConversation chat, RuntimeEvent event) {
    if (event.type == 'context') {
      final context = event.context;
      if (context == null || !_contextEventShouldApply(chat, context)) {
        return;
      }
    }
    final previousSummary = _conversationStore.summaryFor(chat.id);
    var summary = _summaryForChat(chat).copyWith(
      active: false,
      hydrated: _conversationStore.detailFor(chat.id) != null,
    );

    ConversationSummary withStatus(
      String status, {
      bool? running,
      bool? waiting,
      String? preview,
      int? toolCount,
    }) {
      chat.status = status;
      return summary.copyWith(
        status: status,
        running: running,
        waiting: waiting,
        preview: preview,
        toolCount: toolCount,
        updatedAt: DateTime.now(),
      );
    }

    switch (event.type) {
      case 'queued':
        summary = withStatus(
          'queued behind active turn',
          running: true,
          waiting: false,
        );
        break;
      case 'start':
        summary = withStatus('running', running: true, waiting: false);
        break;
      case 'reasoning':
        final reasoning = event.reasoning;
        if (reasoning.isNotEmpty) {
          if (_shouldRetainInactiveAssistantDetail(chat)) {
            final assistant = _ensureAssistantForChat(chat);
            if (assistant.usesMaterializedToolConversationDisplay) {
              _finishRunningToolsForChat(chat);
            }
            assistant.appendReasoning(reasoning);
          }
        }
        summary = withStatus(
          'reasoning',
          running: chat.hasLiveWork,
          waiting: false,
        );
        break;
      case 'tool':
        final tool = event.tool;
        if (tool != null) {
          final summaryTool = _inactiveToolForSummary(chat, tool);
          if (_shouldRetainInactiveAssistantDetail(chat)) {
            _recordRawToolEventTrace(
              chat,
              summaryTool,
              event,
              phase: 'event:inactive',
            );
            _upsertAssistantToolWithDiagnostics(
              chat,
              summaryTool,
              event: event,
              phase: 'assistant:inactive',
            );
          }
          _upsertToolFeedForChat(chat, summaryTool);
        }
        final toolCount = math.max(summary.toolCount, chat.toolFeed.length);
        final hasRunningTool = chat.toolFeed.any((item) => item.running) ||
            (tool?.running ?? false);
        final live = chat.hasLiveWork ||
            (hasRunningTool && !isTerminalConversationStatus(chat.status));
        summary = withStatus(
          live ? 'using tools' : chat.status,
          running: live,
          waiting: false,
          toolCount: math.max(toolCount, 1),
        );
        break;
      case 'ask':
        final ask = event.ask;
        if (ask != null) {
          _ensureAssistantForChat(chat).appendAsk(ask);
        }
        summary = withStatus('waiting', running: true, waiting: true);
        break;
      case 'token_speed':
        final speed = event.tokenSpeed;
        if (speed != null) {
          final assistant = _ensureAssistantForChat(chat);
          if (speed.timeToFirstTokenMs > 0) {
            assistant.ttftMs = speed.timeToFirstTokenMs;
          }
          if (speed.tokensPerSecond > 0) {
            assistant.tokensPerSecond = speed.tokensPerSecond;
          }
        }
        summary = withStatus(
          chat.hasLiveWork ? 'running' : chat.status,
          running: chat.hasLiveWork,
          waiting: false,
        );
        break;
      case 'finish':
        final finishReason = event.finishReason;
        if (finishReason.isNotEmpty) {
          _ensureAssistantForChat(chat).setFinishReason(finishReason);
        }
        break;
      case 'compaction':
        summary = withStatus(
          'compacting context; continuing',
          running: chat.hasLiveWork,
          waiting: false,
        );
        break;
      case 'workforce':
        final workforce = event.workforce;
        if (workforce != null) {
          final scopedWorkforce = scopedWorkforceForChatUpdate(
            chat: chat,
            workforce: workforce,
          );
          if (shouldApplyStreamedWorkforceToChat(
            chat: chat,
            workforce: scopedWorkforce,
          )) {
            if (_shouldRetainInactiveAssistantDetail(chat)) {
              final assistant = _ensureAssistantForChat(chat);
              assistant.workforce = scopedWorkforce;
              _appendWorkforceCompletionReportIfReady(
                  chat, assistant, scopedWorkforce);
            }
            _updateChatWorkforceStatus(chat, scopedWorkforce);
          }
        }
        summary = withStatus(
          chat.status.trim().isEmpty ? 'workforce active' : chat.status,
          running: chat.hasLiveWork,
          waiting: false,
        );
        break;
      case 'heartbeat':
        final status = chat.status.trim();
        summary = summary.copyWith(
          running: chat.hasLiveWork,
          status: (summary.status.trim().isEmpty ||
                      status.startsWith('reconnecting')) &&
                  chat.hasLiveWork
              ? 'running'
              : summary.status,
          updatedAt: DateTime.now(),
        );
        break;
      case 'ui_error_summary':
        if (event.uiErrors != null) {
          chat.status = 'ui errors captured';
        }
        summary = withStatus('ui errors captured', running: chat.hasLiveWork);
        break;
      case 'ui_command':
        summary = withStatus('panel action ready', running: chat.hasLiveWork);
        break;
      case 'error':
        _applyInactiveErrorEventToChat(chat, event);
        summary = ConversationSummary.fromChat(chat, active: false).copyWith(
          hydrated: _conversationStore.detailFor(chat.id) != null,
          running: false,
          status: 'error',
        );
        break;
      case 'done':
        _applyInactiveDoneEventToChat(chat, event);
        summary = ConversationSummary.fromChat(chat, active: false).copyWith(
          hydrated: _conversationStore.detailFor(chat.id) != null,
          running: false,
          status: 'ready',
        );
        break;
      case 'context':
        final context = event.context;
        if (context != null) {
          chat.context = context;
          final notice = _appendContextOverLimitNoticeToChat(chat, context);
          if (notice.isNotEmpty) {
            summary = withStatus(
              'context window over limit',
              running: chat.hasLiveWork,
              waiting: false,
              preview: previewText(notice, max: 140),
            );
          }
        }
        break;
      case 'provider':
      case 'AutoByTaste_state_changed':
        break;
    }

    _conversationStore.upsertSummary(summary);
    final changed = previousSummary == null ||
        conversationSummaryVisibleFieldsChanged(previousSummary, summary);
    if (changed) {
      _queueNotification('conversationSummaries');
    }
    if (event.type == 'done' || event.type == 'error') {
      _queueNotification('conversationSummaries');
    }
    if ((event.type == 'done' || event.type == 'error') &&
        _eventShouldRefreshDiff(event)) {
      _scheduleAutoDiffRefresh();
    }
    _persistRunningChatCache(chat);
  }

  void _applyInactiveDoneEventToChat(
    ChatConversation chat,
    RuntimeEvent event,
  ) {
    _flushInactiveAssistantText(chat: chat, force: true);
    final assistant = _ensureAssistantForChat(chat);
    assistant.turnSummary = event.turnSummary ?? assistant.turnSummary;
    final result = event.result;
    if (result != null) {
      final output = isUnknownAutoByTasteCommandOutput(
        activeInput: chat.activeInput,
        output: result.output,
      )
          ? AutoByTasteBackendCompatibilityMessage()
          : result.output;
      _applyFinalAssistantOutput(chat, assistant, output);
      for (final tool in result.tools) {
        final summaryTool = _inactiveToolForSummary(chat, tool);
        if (_shouldRetainInactiveAssistantDetail(chat)) {
          _upsertAssistantToolWithDiagnostics(
            chat,
            summaryTool,
            event: event,
            phase: 'assistant:inactive_done',
          );
        }
        _upsertToolFeedForChat(chat, summaryTool);
      }
      assistant.turnSummary = result.turnSummary ?? assistant.turnSummary;
      chat.context = result.context;
      _appendContextOverLimitNoticeToChat(chat, result.context);
    }
    _markTurnDoneForChat(chat);
    chat.status = 'ready';
    _markSidebarChatUnreadCompleted(chat.id);
    unawaited(_speakTurnActivitySummaryIfEnabled(chat, assistant));
  }

  void _applyInactiveErrorEventToChat(
    ChatConversation chat,
    RuntimeEvent event,
  ) {
    _flushInactiveAssistantText(chat: chat, force: true);
    final assistant = _ensureAssistantForChat(chat);
    final result = event.result;
    final resultOutput = result?.output ?? '';
    _applyFinalAssistantOutput(chat, assistant, resultOutput);
    for (final tool in result?.tools ?? const <RuntimeTool>[]) {
      final summaryTool = _inactiveToolForSummary(chat, tool);
      if (_shouldRetainInactiveAssistantDetail(chat)) {
        _upsertAssistantToolWithDiagnostics(
          chat,
          summaryTool,
          event: event,
          phase: 'assistant:inactive_error',
        );
      }
      _upsertToolFeedForChat(chat, summaryTool);
    }
    assistant.appendText('\nError: ${event.error}');
    _markTurnDoneForChat(chat);
    assistant.turnSummary =
        result?.turnSummary ?? event.turnSummary ?? assistant.turnSummary;
    if (result?.context != null) {
      chat.context = result!.context;
      _appendContextOverLimitNoticeToChat(chat, result.context);
    }
    chat.status = 'error';
  }

  bool _applyActiveTurnScopedProgressEvent(
    ChatConversation chat,
    RuntimeEvent event,
  ) {
    switch (event.type) {
      case 'status':
        final status = event.status.trim();
        if (status.isEmpty) {
          return false;
        }
        chat.status = status;
        _ensureAssistantForChat(chat).setActivity(status);
        return true;
      case 'reasoning':
        final reasoning = event.reasoning;
        if (reasoning.isEmpty) {
          return false;
        }
        final assistant = _ensureAssistantForChat(chat);
        if (assistant.usesMaterializedToolConversationDisplay) {
          _finishRunningToolsForChat(chat);
        }
        assistant.setActivity('reasoning');
        assistant.appendReasoning(reasoning);
        chat.status = 'reasoning';
        return true;
      case 'tool':
        final tool = event.tool;
        if (tool == null) {
          return false;
        }
        _recordRawToolEventTrace(
          chat,
          tool,
          event,
          phase: 'event:active_fast',
        );
        _upsertAssistantToolWithDiagnostics(
          chat,
          tool,
          event: event,
          phase: 'assistant:active_fast',
        );
        _upsertToolFeedForChat(chat, tool);
        if (chat.toolFeed.any((item) => item.running)) {
          chat.status = 'using tools';
          _ensureAssistantForChat(chat).setActivity('using tools');
        } else if (chat.status == 'using tools') {
          chat.status = 'tool complete';
          _ensureAssistantForChat(chat).setActivity('tool complete');
        }
        return true;
      case 'token_speed':
        final speed = event.tokenSpeed;
        if (speed == null) {
          return false;
        }
        final assistant = chat.activeAssistant;
        if (assistant != null && assistant.role == MessageRole.assistant) {
          if (speed.timeToFirstTokenMs > 0) {
            assistant.ttftMs = speed.timeToFirstTokenMs;
          }
          if (speed.tokensPerSecond > 0) {
            assistant.tokensPerSecond = speed.tokensPerSecond;
          }
        }
        final parts = <String>[];
        if (speed.promptProcessingMs > 0) {
          parts.add('prompt ${speed.promptProcessingMs}ms');
        }
        if (speed.outputTokens > 0) {
          parts.add('${speed.outputTokens} out');
        }
        if (parts.isNotEmpty) {
          chat.status = parts.join(' / ');
          return true;
        }
        return false;
      case 'context':
        final context = event.context;
        if (context == null) {
          return false;
        }
        chat.context = context;
        final notice = _appendContextOverLimitNoticeToChat(chat, context);
        if (notice.isNotEmpty) {
          chat.status = 'context window over limit';
          _ensureAssistantForChat(chat).setActivity(chat.status);
        }
        return true;
      case 'heartbeat':
        final status = chat.status.trim();
        if (status.isEmpty || status.startsWith('reconnecting')) {
          chat.status = 'running';
          return true;
        }
        return false;
      case 'workforce':
        final workforce = event.workforce;
        if (workforce == null) {
          return false;
        }
        final scopedWorkforce = scopedWorkforceForChatUpdate(
          chat: chat,
          workforce: workforce,
        );
        if (!shouldApplyStreamedWorkforceToChat(
          chat: chat,
          workforce: scopedWorkforce,
        )) {
          return false;
        }
        final assistant = _ensureAssistantForChat(chat);
        assistant.workforce = scopedWorkforce;
        _appendWorkforceCompletionReportIfReady(
            chat, assistant, scopedWorkforce);
        _showWorkforceInRightPanel();
        _syncWorkforceSubscriptions();
        _updateChatWorkforceStatus(chat, scopedWorkforce);
        if (chat.status.trim().isNotEmpty) {
          assistant.setActivity(chat.status);
        }
        return true;
      case 'compaction':
        chat.status = 'compacting context; continuing';
        return true;
      default:
        return false;
    }
  }

  bool _activeEventWouldChangeVisibleState(
    ChatConversation chat,
    RuntimeEvent event,
  ) {
    switch (event.type) {
      case 'heartbeat':
        final status = chat.status.trim();
        return status.isEmpty || status.startsWith('reconnecting');
      case 'status':
        final status = event.status.trim();
        if (status.isEmpty) {
          return false;
        }
        final activity = chat.activeAssistant?.activity.trim() ?? '';
        return status != chat.status.trim() || activity != status;
      case 'token_speed':
        final speed = event.tokenSpeed;
        if (speed == null) {
          return false;
        }
        final assistant = chat.activeAssistant;
        final nextTtft = speed.timeToFirstTokenMs > 0
            ? speed.timeToFirstTokenMs
            : assistant?.ttftMs ?? 0;
        final nextTokensPerSecond = speed.tokensPerSecond > 0
            ? speed.tokensPerSecond
            : assistant?.tokensPerSecond ?? 0;
        final parts = <String>[];
        if (speed.promptProcessingMs > 0) {
          parts.add('prompt ${speed.promptProcessingMs}ms');
        }
        if (speed.outputTokens > 0) {
          parts.add('${speed.outputTokens} out');
        }
        final nextStatus = parts.isEmpty ? chat.status : parts.join(' / ');
        return nextTtft != (assistant?.ttftMs ?? 0) ||
            nextTokensPerSecond != (assistant?.tokensPerSecond ?? 0) ||
            nextStatus != chat.status;
      case 'workforce':
        final workforce = event.workforce;
        if (workforce == null) {
          return false;
        }
        final scopedWorkforce = scopedWorkforceForChatUpdate(
          chat: chat,
          workforce: workforce,
        );
        return shouldApplyStreamedWorkforceToChat(
          chat: chat,
          workforce: scopedWorkforce,
        );
      case 'finish':
        final finishReason = event.finishReason.trim();
        if (finishReason.isEmpty) {
          return false;
        }
        return chat.activeAssistant?.finishReason.trim() != finishReason;
      default:
        return true;
    }
  }

  void _scheduleMaterializedAssistantViewFetch(
    ChatConversation chat,
    RuntimeEvent event,
  ) {
    final invalidation = RuntimeTurnViewInvalidation.fromEvent(event);
    if (!_turnViewCache.shouldFetch(invalidation)) {
      return;
    }
    _pendingMaterializedAssistantInvalidations[invalidation.key] = invalidation;
    _materializedAssistantViewFetchTimer ??=
        Timer(const Duration(milliseconds: 120), () {
      _materializedAssistantViewFetchTimer = null;
      final pending = _pendingMaterializedAssistantInvalidations.values
          .toList(growable: false);
      _pendingMaterializedAssistantInvalidations.clear();
      for (final next in pending) {
        final targetChat = _chatForMaterializedViewInvalidation(next) ?? chat;
        unawaited(_fetchAndApplyMaterializedAssistantView(targetChat, next));
      }
    });
  }

  ChatConversation? _chatForMaterializedViewInvalidation(
    RuntimeTurnViewInvalidation invalidation,
  ) {
    for (final chat in _chats) {
      if (canonicalChatHistoryId(chat.id) == invalidation.sessionId ||
          chat.id == invalidation.sessionId) {
        return chat;
      }
    }
    return null;
  }

  Future<void> _fetchAndApplyMaterializedAssistantView(
    ChatConversation chat,
    RuntimeTurnViewInvalidation invalidation,
  ) async {
    final key = invalidation.key;
    _turnViewCache.markFetchStarted(key);
    try {
      final view = await _turnApi.fetchTurnAssistantView(
        workspaceId: invalidation.workspaceId,
        sessionId: invalidation.sessionId,
        turnId: invalidation.turnId,
        assistantMessageId: invalidation.assistantMessageId.trim().isEmpty
            ? 'assistant'
            : invalidation.assistantMessageId,
      );
      if (!_turnViewCache.putAssistantView(key, view)) {
        return;
      }
      _applyMaterializedAssistantView(chat, key, view);
    } catch (_) {
      // Materialized views are an optimization while the migration is in flight.
      // If a runtime is older, the legacy event path below still renders turns.
    } finally {
      _turnViewCache.markFetchFinished(key);
    }
  }

  void _applyMaterializedAssistantView(
    ChatConversation chat,
    RuntimeTurnViewKey key,
    RuntimeAssistantView view,
  ) {
    final chatKey = canonicalChatHistoryId(chat.id).isEmpty
        ? chat.id
        : canonicalChatHistoryId(chat.id);
    _materializedAssistantViewChats.add(chatKey);
    _pendingAssistantText.remove(chat.id);
    _pendingAssistantText.remove(chatKey);
    _pendingAssistantTextFirstWriteAt.remove(chat.id);
    _pendingAssistantTextFirstWriteAt.remove(chatKey);
    _mutateChatAndSummary(chat, () {
      final assistant = _ensureAssistantForChat(chat);
      final viewText = view.text;
      final liveText = assistant.text;
      // vLLM materialized assistant views can briefly be empty when fetched
      // right after the thinking/reasoning phase or before the terminal text
      // row is persisted. Do not replace already-streamed visible output with
      // that empty snapshot; otherwise the conversation appears to clear as
      // soon as thinking completes.
      //
      // The materialized view's text is the *visible answer only* — it never
      // carries the reasoning that was streamed as separate reasoning events
      // (RuntimeAssistantView has no reasoning field). For vLLM the streamed
      // text may contain <think>...</think> tags, and the display gate renders
      // vLLM reasoning from those tags. Replacing that text with the clean view
      // answer therefore erases the reasoning display (and if the view text is
      // empty, the answer too). Skip the replacement when the live message
      // carries reasoning that the view lacks.
      final thinkTagPattern =
          RegExp(r'<\s*think(?:ing)?\b', caseSensitive: false);
      final liveCarriesVllmReasoning = assistant.usesVLLMConversationDisplay &&
          (assistant.hasNonWhitespaceReasoning ||
              thinkTagPattern.hasMatch(liveText));
      final viewLacksReasoning =
          viewText.trim().isEmpty || !thinkTagPattern.hasMatch(viewText);
      final wouldEraseStreamedReasoning =
          liveCarriesVllmReasoning && viewLacksReasoning;
      if (!wouldEraseStreamedReasoning &&
          (viewText.trim().isNotEmpty || liveText.trim().isEmpty) &&
          liveText != viewText) {
        assistant.replaceText(viewText);
      }
      final viewHasFinishReason = view.finishReason.trim().isNotEmpty;
      if (viewHasFinishReason) {
        assistant.setFinishReason(view.finishReason);
      }
      if (chat.busy && !assistant.turnDone) {
        // The turn is still actively streaming. A vLLM materialized view can
        // carry a finish_reason for a single model completion while the agent
        // loop is mid-flight (it will continue with tool calls / tool results
        // and more completions). Calling markTurnDone() here would prematurely
        // set turnDone=true, which trips the clearOldActivityForFinalOutput UI
        // compaction and hides the streamed activity transcript (tool calls,
        // results, paged activity) before the turn is actually over — the
        // "thinking completes and all activity clears" symptom. So while the
        // turn is busy we only finalize tool spinners (so completed tool chips
        // don't stay stuck "running") and keep the activity status live. The
        // real terminal transition is owned by the 'done'/'error' runtime
        // events via _markTurnDoneForChat.
        _finishRunningToolsForChat(chat);
        assistant.setActivity('streaming');
        chat.status = 'running';
      } else {
        // The turn is genuinely over (chat not busy, already done, or never
        // started). A materialized vLLM view fetch may complete after the
        // terminal event, or may itself be the first UI-visible terminal signal
        // for transports that hold the connection open after the terminal frame.
        // Finalize tool spinners and the activity status so chips don't stay
        // "running" once the view is terminal.
        if (!assistant.turnDone) {
          assistant.markTurnDone();
        }
        _finishRunningToolsForChat(chat);
        assistant.setActivity('');
        chat.status =
            isTerminalConversationStatus(chat.status) ? chat.status : 'ready';
      }
    });
    _queueNotification('activeTurn', chat: chat);
    if (_chatIsActive(chat)) {
      _scrollToBottomIfActive(chat);
    }
  }

  void _applyEventToChat(ChatConversation chat, RuntimeEvent event) {
    _diagnosticsProbe.recordEvent(
      event,
      chatId: chat.id,
      active: _chatIsActive(chat),
    );
    if (_shouldBufferHydrationEvent(chat, event)) {
      _bufferHydrationEvent(chat, event);
      _applyHydratingEventToSummary(chat, event);
      return;
    }
    if (event.type == 'view.invalidated') {
      if (_chatIsActive(chat)) {
        // Set activity immediately so the assistant message shows its
        // streaming status as soon as the materialized view path is
        // detected. The materialized view fetch is async, but we must not
        // wait for it to complete before showing that we're in the vLLm
        // streaming path; otherwise the assistant message appears without
        // an activity indicator until the fetch completes.
        _ensureAssistantForChat(chat).setActivity('streaming');
        chat.status = chat.busy ? 'running' : chat.status;
        _scheduleMaterializedAssistantViewFetch(chat, event);
      }
      return;
    }
    if (event.type == 'text') {
      _queueAssistantText(chat, event.text, receivedAt: event.receivedAt);
      if (_chatIsActive(chat)) {
        _recordConversationOrderTrace(
          chat: chat,
          phase: 'active-running-text-queued',
          event: event,
          note: 'queuedChars=${event.text.length}',
        );
      }
      return;
    }
    final shouldFlushPendingTextForEvent = event.type == 'tool' ||
        event.type == 'ask' ||
        event.type == 'reasoning' ||
        event.type == 'done' ||
        event.type == 'error' ||
        event.type == 'compaction' ||
        event.type == 'ui_command' ||
        event.type == 'finish';
    if (shouldFlushPendingTextForEvent) {
      if (event.type == 'ask' ||
          event.type == 'done' ||
          event.type == 'error' ||
          event.type == 'stopped') {
        _flushPendingAssistantTextForTerminal(chat);
      } else {
        _flushPendingAssistantText(
          chat: chat,
          activeTurnOnly: false,
          force: true,
        );
      }
    }
    _chatPerformanceProbe.recordChatEvent(
      chatId: chat.id,
      active: _chatIsActive(chat),
      eventType: event.type,
    );
    if (!mounted) {
      return;
    }
    if (!_chatIsActive(chat)) {
      _applyInactiveEventToSummary(chat, event);
      return;
    }
    if (event.type == 'context') {
      final context = event.context;
      if (context == null || !_contextEventShouldApply(chat, context)) {
        return;
      }
    }
    if (!_activeEventWouldChangeVisibleState(chat, event)) {
      return;
    }
    final decision = _chatPerformanceGovernor.evaluate(
      _chatPerformanceSnapshotFor(chat),
      eventKind: chatPerformanceEventKindForRuntimeType(event.type),
      chatActive: true,
      userNearBottom: _isScrollNearBottom(),
    );
    if (decision.flushPendingTextNow) {
      _flushPendingAssistantTextForTerminal(chat);
    }
    if (decision.notifyActiveTurn) {
      final applied = _applyActiveTurnScopedProgressEvent(chat, event);
      if (applied) {
        _queueNotification('activeTurn', chat: chat);
        if (decision.notifySummaries) {
          _upsertSummaryForChat(chat);
        }
        if (decision.scrollAction != ChatPerformanceScrollAction.none) {
          _scrollToBottomIfActive(chat);
        }
        return;
      }
    }
    if (event.type == 'ui_command') {
      final command = event.uiCommand;
      if (command == null) {
        _appendRightPanelCommandResultToChat(
          chat,
          const RightPanelCommandResult(
            commandId: '',
            ok: false,
            message: 'missing UI command payload',
          ),
        );
        return;
      }
      unawaited(_executeRightPanelCommandForChat(chat, command));
      return;
    }
    final terminalEvent = event.type == 'done' || event.type == 'error';
    // These event types mutate home-shell chrome (the `_session`/page-visibility
    // state read by the title bar / mainSurface switch) in addition to
    // conversation state. Marking them ensures the flush keeps a real setState
    // for that batch so the chrome refreshes; all other event types only touch
    // conversation-surface state and rebuild via _activeConversationRevision.
    const shellChromeEventTypes = <String>{
      'ask',
      'AutoByTaste_state_changed',
      'provider',
    };
    final affectsShellChrome =
        shellChromeEventTypes.contains(event.type) || terminalEvent;
    _bufferStreamEventState(
      () {
        switch (event.type) {
          case 'status':
            final status = event.status.trim();
            if (status.isNotEmpty) {
              chat.status = status;
              _ensureAssistantForChat(chat).setActivity(status);
            }
            break;
          case 'queued':
            chat.status = 'queued behind active turn';
            break;
          case 'start':
            chat.status = 'running';
            break;
          case 'reasoning':
            final reasoning = event.reasoning;
            if (reasoning.isNotEmpty) {
              final assistant = _ensureAssistantForChat(chat);
              if (assistant.usesMaterializedToolConversationDisplay) {
                _finishRunningToolsForChat(chat);
              }
              assistant.setActivity('reasoning');
              assistant.appendReasoning(reasoning);
              chat.status = 'reasoning';
            }
            break;
          case 'tool':
            final tool = event.tool;
            if (tool != null) {
              _recordRawToolEventTrace(
                chat,
                tool,
                event,
                phase: 'event:active',
              );
              _upsertAssistantToolWithDiagnostics(
                chat,
                tool,
                event: event,
                phase: 'assistant:active',
              );
              _upsertToolFeedForChat(chat, tool);
              if (chat.toolFeed.any((item) => item.running)) {
                chat.status = 'using tools';
                _ensureAssistantForChat(chat).setActivity('using tools');
              } else if (chat.status == 'using tools') {
                chat.status = 'tool complete';
                _ensureAssistantForChat(chat).setActivity('tool complete');
              }
            }
            break;
          case 'ask':
            final ask = event.ask;
            if (ask != null) {
              _pluginsPageVisible = false;
              _providerManagerPageVisible = false;
              _settingsPageVisible = false;
              chat.status = 'waiting';
              _ensureAssistantForChat(chat).appendAsk(ask);
            }
            break;
          case 'context':
            final context = event.context;
            if (context != null) {
              chat.context = context;
              final notice = _appendContextOverLimitNoticeToChat(chat, context);
              if (notice.isNotEmpty) {
                chat.status = 'context window over limit';
              }
            }
            break;
          case 'AutoByTaste_state_changed':
            final autobytaste = event.autoByTaste;
            final session = _session;
            if (autobytaste != null && session != null) {
              _session = session.copyWith(AutoByTaste: autobytaste);
              _applyRuntimeAutoByTasteStatus(autobytaste);
              chat.status = autobytaste.active
                  ? autobytaste.label
                  : 'AutoByTaste inactive';
            }
            break;
          case 'provider':
            final provider = event.provider;
            final session = _session;
            if (provider != null && session != null) {
              _session = session.copyWith(
                model: provider.model.isEmpty ? null : provider.model,
                provider: provider.provider.isEmpty ? null : provider.provider,
                contextMax:
                    provider.contextMax == 0 ? null : provider.contextMax,
              );
              if (provider.provider.trim().isNotEmpty) {
                _providerChoices = markActiveProviderChoice(
                    _providerChoices, provider.provider);
              }
              if (provider.contextMax > 0 && chat.context != null) {
                chat.context = RuntimeContext(
                    used: chat.context!.used, max: provider.contextMax);
              }
            }
            break;
          case 'token_speed':
            final speed = event.tokenSpeed;
            if (speed != null) {
              // Store performance metrics on the active assistant message for hover display.
              final assistant = chat.activeAssistant;
              if (assistant != null &&
                  assistant.role == MessageRole.assistant) {
                if (speed.timeToFirstTokenMs > 0) {
                  assistant.ttftMs = speed.timeToFirstTokenMs;
                }
                if (speed.tokensPerSecond > 0) {
                  assistant.tokensPerSecond = speed.tokensPerSecond;
                }
              }
              final parts = <String>[];
              if (speed.promptProcessingMs > 0) {
                parts.add('prompt ${speed.promptProcessingMs}ms');
              }
              if (speed.outputTokens > 0) {
                parts.add('${speed.outputTokens} out');
              }
              if (parts.isNotEmpty) {
                chat.status = parts.join(' / ');
              }
            }
            break;
          case 'finish':
            final finishReason = event.finishReason;
            if (finishReason.isNotEmpty) {
              _ensureAssistantForChat(chat).setFinishReason(finishReason);
            }
            break;
          case 'compaction':
            chat.status = 'compacting context; continuing';
            break;
          case 'workforce':
            final workforce = event.workforce;
            if (workforce != null) {
              final scopedWorkforce = scopedWorkforceForChatUpdate(
                chat: chat,
                workforce: workforce,
              );
              if (!shouldApplyStreamedWorkforceToChat(
                chat: chat,
                workforce: scopedWorkforce,
              )) {
                break;
              }
              final assistant = _ensureAssistantForChat(chat);
              assistant.workforce = scopedWorkforce;
              _appendWorkforceCompletionReportIfReady(
                  chat, assistant, scopedWorkforce);
              _showWorkforceInRightPanel();
              _syncWorkforceSubscriptions();
              _updateChatWorkforceStatus(chat, scopedWorkforce);
            }
            break;
          case 'heartbeat':
            final status = chat.status.trim();
            if (status.isEmpty || status.startsWith('reconnecting')) {
              chat.status = 'running';
            }
            break;
          case 'ui_error_summary':
            if (event.uiErrors != null) {
              chat.status = 'ui errors captured';
            }
            break;
          case 'error':
            final assistant = _ensureAssistantForChat(chat);
            final resultOutput = event.result?.output ?? '';
            _applyFinalAssistantOutput(chat, assistant, resultOutput);
            assistant.appendText('\nError: ${event.error}');
            _markTurnDoneForChat(chat);
            assistant.turnSummary = event.result?.turnSummary ??
                event.turnSummary ??
                assistant.turnSummary;
            if (event.result?.context != null) {
              chat.context = event.result!.context;
              _appendContextOverLimitNoticeToChat(chat, event.result!.context);
            }
            chat.status = 'error';
            break;
          case 'done':
            final assistant = _ensureAssistantForChat(chat);
            assistant.turnSummary = event.turnSummary ?? assistant.turnSummary;
            final result = event.result;
            if (result != null) {
              final output = isUnknownAutoByTasteCommandOutput(
                activeInput: chat.activeInput,
                output: result.output,
              )
                  ? AutoByTasteBackendCompatibilityMessage()
                  : result.output;
              _applyFinalAssistantOutput(chat, assistant, output);
              for (final tool in result.tools) {
                _upsertAssistantToolWithDiagnostics(
                  chat,
                  tool,
                  event: event,
                  phase: 'assistant:done',
                );
                _upsertToolFeedForChat(chat, tool);
              }
              assistant.turnSummary =
                  result.turnSummary ?? assistant.turnSummary;
              chat.context = result.context;
              _appendContextOverLimitNoticeToChat(chat, result.context);
              final provider = result.provider;
              final session = _session;
              if (provider != null && session != null) {
                _session = session.copyWith(
                  model: provider.model.isEmpty ? null : provider.model,
                  provider:
                      provider.provider.isEmpty ? null : provider.provider,
                  contextMax:
                      provider.contextMax == 0 ? null : provider.contextMax,
                );
                if (provider.provider.trim().isNotEmpty) {
                  _providerChoices = markActiveProviderChoice(
                      _providerChoices, provider.provider);
                }
              }
            }
            _markTurnDoneForChat(chat);
            chat.status = 'ready';
            unawaited(_speakTurnActivitySummaryIfEnabled(chat, assistant));
            break;
        }
      },
      forceFlush: terminalEvent,
      affectsShellChrome: affectsShellChrome,
    );
    _recordConversationOrderTrace(
      chat: chat,
      phase: 'active-running-event-applied',
      event: event,
    );
    _recordRunningVsHydratedConversationTrace(
      chat: chat,
      phase: 'active-running-event-applied',
      event: event,
    );
    _upsertSummaryForChat(chat);
    _queueNotification('conversationSummaries');
    if (_chatIsActive(chat)) {
      _queueNotification('activeConversation', chat: chat);
      if (event.type == 'ask') {
        _focusNode.requestFocus();
      }
    }
    if (_eventShouldRefreshDiff(event)) {
      _bufferStreamEventState(
        () {
          _reviewDiffScope = ReviewDiffScope.latestTurn;
          _reviewTabOpen = true;
          _reviewMode = ReviewPanelMode.review;
        },
        affectsShellChrome: true,
      );
      _scheduleAutoDiffRefresh();
    }
    _scrollToBottomIfActive(chat);
  }

  Future<void> _speakTurnActivitySummaryIfEnabled(
    ChatConversation chat,
    ChatMessage assistant,
  ) async {
    final audioSettings = _settings?.workspace.settings.audioInference ??
        AudioInferenceSettings.defaults();
    if (!audioSettings.enabled ||
        !audioSettings.speakAloudTurnActivitySummary) {
      return;
    }
    if (!_chatIsActive(chat)) {
      return;
    }
    final text = _turnActivitySummarySpeechText(chat, assistant).trim();
    if (text.isEmpty) {
      return;
    }
    try {
      final audio = await _audioInferenceApi.synthesizeSpeech(
        text,
        voice: audioSettings.speakAloudVoice,
        format: 'wav',
      );
      if (!mounted || audio.bytes.isEmpty || !_chatIsActive(chat)) {
        return;
      }
      await _turnSummaryAudioPlayer.stop();
      await playSynthesizedWavBytes(_turnSummaryAudioPlayer, audio.bytes);
    } catch (_) {
      // Speech playback is a best-effort accessibility affordance; failures
      // should not affect the completed turn or surface noisy errors.
    }
  }

  String _turnActivitySummarySpeechText(
    ChatConversation chat,
    ChatMessage assistant,
  ) {
    final summary = assistant.turnSummary;
    if (summary != null && summary.hasChanges) {
      final changed = summary.changedFiles.length;
      final additions = summary.totalAdded;
      final removals = summary.totalRemoved;
      final parts = <String>[
        'Turn complete.',
        if (changed > 0)
          '$changed ${changed == 1 ? 'file was' : 'files were'} changed.',
        if (additions > 0 || removals > 0)
          '$additions additions and $removals removals.',
      ];
      return parts.join(' ');
    }
    final output = assistant.text.trim().replaceAll(RegExp(r'\s+'), ' ');
    if (output.isNotEmpty) {
      return output.length <= 360 ? output : '${output.substring(0, 360)}.';
    }
    final status = chat.status.trim();
    return status.isEmpty ? 'Turn complete.' : 'Turn complete. $status.';
  }

  Future<void> _executeRightPanelCommandForChat(
    ChatConversation chat,
    RightPanelCommand command,
  ) async {
    final result = await _executeRightPanelCommand(command);
    if (!mounted) {
      return;
    }
    _appendRightPanelCommandResultToChat(chat, result);
  }

  void _appendRightPanelCommandResultToChat(
    ChatConversation chat,
    RightPanelCommandResult result,
  ) {
    final message = result.ok
        ? result.message.trim()
        : 'Could not run panel command: ${result.message.trim()}';
    if (message.isEmpty) {
      return;
    }
    _mutateChatAndSummary(chat, () {
      _ensureAssistantForChat(chat).appendText('\n[$message]\n');
      if (!result.ok) {
        chat.status = 'ui command failed';
      }
    });
    _scrollToBottomIfActive(chat);
  }
}
