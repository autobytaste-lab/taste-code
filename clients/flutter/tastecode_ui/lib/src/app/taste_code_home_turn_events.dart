// Extracted from taste_code_home.dart to keep home state maintainable.
part of '../tastecode_ui.dart';

extension _TasteCodeHomeTurnEvents on _TasteCodeHomeState {
  bool _chatIsActive(ChatConversation chat) => chat.id == _activeChatId;

  bool _shouldBufferHydrationEvent(ChatConversation chat, RuntimeEvent event) {
    return _hydratingChatIds.contains(chat.id);
  }

  void _bufferHydrationEvent(ChatConversation chat, RuntimeEvent event) {
    final events = _hydrationBufferedEvents.putIfAbsent(
      chat.id,
      () => <RuntimeEvent>[],
    );
    if (event.seq > 0 && events.any((existing) => existing.seq == event.seq)) {
      return;
    }
    events.add(event);
    _chatPerformanceProbe.recordHydrationBufferedEvent(
      chatId: chat.id,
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
    _notifyConversationSummariesChanged();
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
    final events = _hydrationBufferedEvents.remove(chat.id);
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
      chatId: chat.id,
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
      _notifyConversationSummariesChanged();
    }
  }

  void _applyActiveAssistantTextToSummary(ChatConversation chat, String text) {
    if (text.isEmpty) {
      return;
    }
    final current = _conversationStore.summaryFor(chat.id);
    if (current == null) {
      _upsertSummaryForChat(chat);
      return;
    }
    final assistantText = chat.activeAssistant?.text ?? '';
    var preview = current.preview;
    if (assistantText.trim().isNotEmpty &&
        (assistantText.length <= 560 || !preview.endsWith('...'))) {
      preview = previewText(assistantText, max: 140);
    }
    _conversationStore.upsertSummary(
      current.copyWith(
        preview: preview,
        running: chat.hasLiveWork,
        waiting: chat.status == 'waiting',
        status: chat.status,
        active: _chatIsActive(chat),
        hydrated: _conversationStore.detailFor(chat.id) != null,
        updatedAt: DateTime.now(),
      ),
    );
  }

  void _appendInactiveAssistantText(ChatConversation chat, String text) {
    final hadSummary = _conversationStore.summaryFor(chat.id) != null;
    final retainText = _shouldRetainInactiveAssistantDetail(chat);
    if (retainText) {
      _ensureAssistantForChat(chat).appendText(text);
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
    final outputToInsert = finalAssistantOutputToInsert(assistant, output);
    if (outputToInsert.trim().isNotEmpty) {
      assistant.insertTextBeforeToolsWhenEmpty(outputToInsert);
    }
    if (chat.inactiveStreamTextCompacted && output.trim().isNotEmpty) {
      chat.inactiveStreamTextCompacted = false;
    }
  }

  void _upsertSummaryForChat(ChatConversation chat, {bool notify = false}) {
    _conversationStore.upsertSummary(
      ConversationSummary.fromChat(
        chat,
        active: _chatIsActive(chat),
      ).copyWith(hydrated: _conversationStore.detailFor(chat.id) != null),
    );
    if (notify) {
      _notifyConversationSummariesChanged();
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
      _setHomeState(mutate);
      _upsertSummaryForChat(chat);
      return;
    }
    mutate();
    _upsertSummaryForChat(chat, notify: true);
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

  String _appendCompactionNoticeToChat(
    ChatConversation chat,
    RuntimeCompaction compaction,
  ) {
    final notice = formatRuntimeCompactionNotice(compaction);
    if (notice.isEmpty) {
      return '';
    }
    final key = [
      compaction.reason,
      compaction.taskKind,
      compaction.backupId,
      compaction.removedMessageCount.toString(),
      compaction.beforeTokens.toString(),
      compaction.afterTokens.toString(),
    ].join('|');
    if (!chat.compactionNoticeKeys.add(key)) {
      return '';
    }
    _ensureAssistantForChat(chat).appendText('\n$notice\n');
    return notice;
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
            if (assistant.usesLMStudioConversationDisplay) {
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
            _ensureAssistantForChat(chat).upsertTool(summaryTool);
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
        final compaction = event.compaction;
        var notice = '';
        if (compaction != null && _shouldRetainInactiveAssistantDetail(chat)) {
          notice = _appendCompactionNoticeToChat(chat, compaction);
        }
        summary = withStatus(
          'compacting context; continuing',
          running: chat.hasLiveWork,
          waiting: false,
          preview: notice.isEmpty
              ? 'Context compacted; continuing'
              : previewText(notice, max: 140),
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
        final errorSummary = event.uiErrors;
        if (errorSummary != null) {
          if (_shouldRetainInactiveAssistantDetail(chat)) {
            _ensureAssistantForChat(chat)
                .appendText(formatRuntimeUIErrorSummary(errorSummary));
          }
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
      case 'superpower_state_changed':
        break;
    }

    _conversationStore.upsertSummary(summary);
    final changed = previousSummary == null ||
        conversationSummaryVisibleFieldsChanged(previousSummary, summary);
    if (changed) {
      _notifyConversationSummariesChanged();
    }
    if ((event.type == 'done' || event.type == 'error') &&
        _eventShouldRefreshDiff(event)) {
      _scheduleAutoDiffRefresh();
    }
  }

  void _applyInactiveDoneEventToChat(
    ChatConversation chat,
    RuntimeEvent event,
  ) {
    final assistant = _ensureAssistantForChat(chat);
    assistant.turnSummary = event.turnSummary ?? assistant.turnSummary;
    final result = event.result;
    if (result != null) {
      final output = isUnknownSuperpowerCommandOutput(
        activeInput: chat.activeInput,
        output: result.output,
      )
          ? superpowerBackendCompatibilityMessage()
          : result.output;
      _applyFinalAssistantOutput(chat, assistant, output);
      for (final tool in result.tools) {
        final summaryTool = _inactiveToolForSummary(chat, tool);
        if (_shouldRetainInactiveAssistantDetail(chat)) {
          assistant.upsertTool(summaryTool);
        }
        _upsertToolFeedForChat(chat, summaryTool);
      }
      assistant.turnSummary = result.turnSummary ?? assistant.turnSummary;
      chat.context = result.context;
      _appendContextOverLimitNoticeToChat(chat, result.context);
    }
    _markTurnDoneForChat(chat);
    chat.status = 'ready';
  }

  void _applyInactiveErrorEventToChat(
    ChatConversation chat,
    RuntimeEvent event,
  ) {
    final assistant = _ensureAssistantForChat(chat);
    final result = event.result;
    final resultOutput = result?.output ?? '';
    _applyFinalAssistantOutput(chat, assistant, resultOutput);
    for (final tool in result?.tools ?? const <RuntimeTool>[]) {
      final summaryTool = _inactiveToolForSummary(chat, tool);
      if (_shouldRetainInactiveAssistantDetail(chat)) {
        assistant.upsertTool(summaryTool);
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
        if (assistant.usesLMStudioConversationDisplay) {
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
        _ensureAssistantForChat(chat).upsertTool(tool);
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
      case 'heartbeat':
        final status = chat.status.trim();
        if (status.isEmpty || status.startsWith('reconnecting')) {
          chat.status = 'running';
          return true;
        }
        return false;
      case 'compaction':
        final compaction = event.compaction;
        if (compaction != null) {
          _appendCompactionNoticeToChat(chat, compaction);
        }
        chat.status = 'compacting context; continuing';
        _ensureAssistantForChat(chat).setActivity(chat.status);
        return true;
      default:
        return false;
    }
  }

  void _applyEventToChat(ChatConversation chat, RuntimeEvent event) {
    if (_shouldBufferHydrationEvent(chat, event)) {
      _bufferHydrationEvent(chat, event);
      _applyHydratingEventToSummary(chat, event);
      return;
    }
    if (event.type == 'text') {
      _queueAssistantText(chat, event.text);
      return;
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
    final decision = _chatPerformanceGovernor.evaluate(
      _chatPerformanceSnapshotFor(chat),
      eventKind: chatPerformanceEventKindForRuntimeType(event.type),
      chatActive: true,
      userNearBottom: _isScrollNearBottom(),
    );
    final shouldFlushPendingTextForEvent = event.type == 'tool' ||
        event.type == 'ask' ||
        event.type == 'reasoning' ||
        event.type == 'done' ||
        event.type == 'error' ||
        event.type == 'compaction' ||
        event.type == 'ui_error_summary' ||
        event.type == 'ui_command';
    if (shouldFlushPendingTextForEvent || decision.flushPendingTextNow) {
      if (decision.flushPendingTextNow ||
          event.type == 'ask' ||
          event.type == 'done' ||
          event.type == 'error' ||
          event.type == 'stopped') {
        _flushPendingAssistantTextForTerminal(chat);
      } else {
        _flushPendingAssistantText(
          chat: chat,
          activeTurnOnly: decision.notifyActiveTurn,
          force: true,
        );
      }
    }
    if (decision.notifyActiveTurn) {
      final applied = _applyActiveTurnScopedProgressEvent(chat, event);
      if (applied) {
        _notifyActiveTurnChanged(chat);
        if (decision.notifySummaries) {
          _upsertSummaryForChat(chat);
        }
        if (decision.scrollAction != ChatPerformanceScrollAction.none) {
          _scrollToBottomIfActive(chat);
        }
        return;
      }
    }
    if (event.type == 'context') {
      final context = event.context;
      if (context == null || !_contextEventShouldApply(chat, context)) {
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
    _setHomeState(() {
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
            if (assistant.usesLMStudioConversationDisplay) {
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
            _ensureAssistantForChat(chat).upsertTool(tool);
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
        case 'superpower_state_changed':
          final superpower = event.superpower;
          final session = _session;
          if (superpower != null && session != null) {
            _session = session.copyWith(superpower: superpower);
            _applyRuntimeSuperpowerStatus(superpower);
            chat.status =
                superpower.active ? superpower.label : 'superpower inactive';
          }
          break;
        case 'provider':
          final provider = event.provider;
          final session = _session;
          if (provider != null && session != null) {
            _session = session.copyWith(
              model: provider.model.isEmpty ? null : provider.model,
              provider: provider.provider.isEmpty ? null : provider.provider,
              contextMax: provider.contextMax == 0 ? null : provider.contextMax,
            );
            if (provider.provider.trim().isNotEmpty) {
              _providerChoices =
                  markActiveProviderChoice(_providerChoices, provider.provider);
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
          final compaction = event.compaction;
          if (compaction != null) {
            _appendCompactionNoticeToChat(chat, compaction);
          }
          chat.status = 'compacting context; continuing';
          _ensureAssistantForChat(chat).setActivity(chat.status);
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
          final summary = event.uiErrors;
          if (summary != null) {
            final assistant = _ensureAssistantForChat(chat);
            assistant.appendText(formatRuntimeUIErrorSummary(summary));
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
            final output = isUnknownSuperpowerCommandOutput(
              activeInput: chat.activeInput,
              output: result.output,
            )
                ? superpowerBackendCompatibilityMessage()
                : result.output;
            _applyFinalAssistantOutput(chat, assistant, output);
            for (final tool in result.tools) {
              assistant.upsertTool(tool);
              _upsertToolFeedForChat(chat, tool);
            }
            assistant.turnSummary = result.turnSummary ?? assistant.turnSummary;
            chat.context = result.context;
            _appendContextOverLimitNoticeToChat(chat, result.context);
            final provider = result.provider;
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
            }
          }
          _markTurnDoneForChat(chat);
          chat.status = 'ready';
          break;
      }
    });
    _upsertSummaryForChat(chat);
    if (_eventShouldRefreshDiff(event)) {
      _setHomeState(() {
        _reviewDiffScope = ReviewDiffScope.latestTurn;
        _reviewTabOpen = true;
        _reviewMode = ReviewPanelMode.review;
      });
      _scheduleAutoDiffRefresh();
    }
    _scrollToBottomIfActive(chat);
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
    _setHomeState(() {
      _ensureAssistantForChat(chat).appendText('\n[$message]\n');
      if (!result.ok) {
        chat.status = 'ui command failed';
      }
    });
    _upsertSummaryForChat(chat);
    _scrollToBottomIfActive(chat);
  }
}
