// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Extracted from taste_code_home.dart to keep home state maintainable.
part of '../tastecode_ui.dart';

extension _TasteCodeHomeTurnStream on _TasteCodeHomeState {
  Future<void> _stopActiveChatTurn() async {
    final chat = _activeChat;
    final subscription = chat.activeTurnSubscription;
    final activeWorkforce = chat.activeAssistant?.workforce;
    final teamIsWorking = (activeWorkforce?.hasActiveAgents ?? false) ||
        _messages.any((message) => message.workforce?.hasActiveAgents ?? false);
    if (!chat.busy && !teamIsWorking) {
      return;
    }
    _setHomeState(() {
      chat.stopRequested = true;
      chat.status = 'stopping';
    });
    try {
      await _turnApi.stopTurn(
        chatId: chat.id,
        workspaceRoot: chat.workspacePath,
      );
    } catch (_) {
      // Older runtime servers may not expose explicit stop yet.
    }
    if (subscription == null) {
      _mutateChatAndSummary(chat, () {
        chat.activeTurnSubscription = null;
        chat.activeTurnDone = null;
        chat.activeInput = '';
        chat.busy = false;
        chat.stopRequested = false;
        _markChatTurnStopped(chat);
      });
      _syncTurnElapsedTimer();
      return;
    }
    // Start transport teardown, but do not await it. Some HTTP/proxy/client
    // stacks keep the cancellation future pending until EOF, which leaves the
    // conversation visibly stuck in "stopping" with no usable stop control.
    unawaited(subscription.cancel().catchError((_) {}));
    final done = chat.activeTurnDone;
    if (done != null && !done.isCompleted) {
      done.complete();
    }
    // Do not wait for the stream runner's finally block to repaint the local
    // state. The runtime has accepted our stop request (or this is an older
    // runtime where cancelling the client stream is the only available signal),
    // so make the sidebar/composer stop treating this chat as live immediately.
    _flushPendingAssistantText(chat: chat, force: true);
    _mutateChatAndSummary(chat, () {
      chat.activeTurnSubscription = null;
      chat.activeTurnDone = null;
      chat.activeInput = '';
      chat.busy = false;
      _markChatTurnStopped(chat);
    });
    _syncTurnElapsedTimer();
  }

  void _markChatTurnStopped(ChatConversation chat) {
    final assistant = chat.activeAssistant;
    if (assistant != null) {
      final alreadyMarkedStopped =
          assistant.finishReason.trim().toLowerCase() == 'stopped by user';
      if (!alreadyMarkedStopped) {
        if (assistant.text.trim().isEmpty) {
          assistant.setText('Stopped.');
        } else {
          assistant.appendText('\nStopped.\n');
        }
        assistant.setFinishReason('stopped by user');
      }
      _markTurnDoneForChat(chat);
    }
    chat.status = 'stopped';
  }

  Future<void> _stopWorkforceTeam(String teamId) async {
    final normalizedTeamId = teamId.trim();
    if (normalizedTeamId.isEmpty) {
      return;
    }
    _setHomeState(() {
      _status = 'stopping team';
      for (final chat in _chats) {
        _markWorkforceTeamStopping(chat, normalizedTeamId);
      }
    });
    try {
      await _api.stopWorkforceTeam(
        normalizedTeamId,
        cwd: normalizeWorkspacePath(_workspacePath),
      );
    } catch (_) {
      // Keep the UI responsive even if an older runtime does not expose team
      // deletion yet; the turn-level stop path may still be available.
    }
    final keys = _workforceSubscriptions.keys
        .where((key) => key.contains('|team:$normalizedTeamId'))
        .toList(growable: false);
    for (final key in keys) {
      unawaited(_workforceSubscriptions.remove(key)?.cancel());
      _workforceReconnectTimers.remove(key)?.cancel();
    }
    _setHomeState(() {
      for (final chat in _chats) {
        _markWorkforceTeamStopped(chat, normalizedTeamId);
      }
      if (_activeChat.status == 'stopping team') {
        _activeChat.status = 'team stopped';
      }
    });
    _queueNotification('conversationSummaries');
    _syncWorkforceSubscriptions();
  }

  void _markWorkforceTeamStopping(
    ChatConversation chat,
    String teamId,
  ) {
    _updateTrackedWorkforceForChat(
      chat,
      (workforce) => _workforceWithTeamStatus(
        workforce,
        teamId,
        status: 'stopping',
        activity: 'Stopping team…',
      ),
    );
    _upsertSummaryForChat(chat);
  }

  void _markWorkforceTeamStopped(
    ChatConversation chat,
    String teamId,
  ) {
    _updateTrackedWorkforceForChat(
      chat,
      (workforce) => _workforceWithTeamStatus(
        workforce,
        teamId,
        status: 'cancelled',
        activity: 'Team stopped',
      ),
    );
    final workforce = trackedWorkforceForChat(chat);
    if (workforce != null && !workforce.hasActiveAgents && chat.busy) {
      chat.busy = false;
      chat.activeAssistant?.markTurnDone(DateTime.now());
      chat.status = 'team stopped';
    }
    _upsertSummaryForChat(chat);
  }

  void _updateTrackedWorkforceForChat(
    ChatConversation chat,
    RuntimeWorkforce Function(RuntimeWorkforce workforce) update,
  ) {
    final assistant = trackedWorkforceMessageForChat(chat);
    final workforce = assistant?.workforce;
    if (assistant == null || workforce == null || workforce.isEmpty) {
      return;
    }
    assistant.workforce = update(workforce);
  }

  RuntimeWorkforce _workforceWithTeamStatus(
    RuntimeWorkforce workforce,
    String teamId, {
    required String status,
    required String activity,
  }) {
    final normalizedTeamId = teamId.trim();
    RuntimeWorkforceAgent updateAgent(RuntimeWorkforceAgent agent) {
      final belongsToTeam = agent.teamId.trim() == normalizedTeamId;
      if (!belongsToTeam || agent.isTerminal) {
        return agent;
      }
      return RuntimeWorkforceAgent(
        agentId: agent.agentId,
        teamId: agent.teamId,
        name: agent.name,
        status: status,
        activity: activity,
        responsibility: agent.responsibility,
        model: agent.model,
        provider: agent.provider,
        workspaceMode: agent.workspaceMode,
        error: agent.error,
        blocker: agent.blocker,
        derivedState: agent.derivedState,
        resultSummary: agent.resultSummary,
        resultDetail: agent.resultDetail,
        conversation: agent.conversation,
        fullConversation: agent.fullConversation,
        laneEvents: agent.laneEvents,
        usage: agent.usage,
        outputFile: agent.outputFile,
        manifestFile: agent.manifestFile,
      );
    }

    return RuntimeWorkforce(
      source: workforce.source,
      teams: workforce.teams.map((team) {
        if (team.teamId.trim() != normalizedTeamId) {
          return team;
        }
        final agents = team.agents.map(updateAgent).toList(growable: false);
        return team.copyWith(
          status: status,
          agents: agents,
          summary: RuntimeWorkforceSummary.fromAgents(agents),
        );
      }).toList(growable: false),
      agents: workforce.agents.map(updateAgent).toList(growable: false),
    );
  }

  Future<void> _sendCurrentInput() async {
    final chat = _activeChat;
    final typedInput = _inputController.text.trim();
    final attachments = List<ChatAttachment>.from(_pendingAttachments);
    if (typedInput.isEmpty && attachments.isEmpty) {
      return;
    }
    final mentionedSkills = _skillsMentionedInInput(typedInput);
    final promptInput = _inputWithoutRecognizedSkillMentions(
      typedInput,
      mentionedSkills,
    );
    if (promptInput.isEmpty && attachments.isEmpty) {
      _inputController.clear();
      _steerPromptController.clear();
      _setHomeState(() {
        _pendingAttachments = const [];
        _attachmentDropActive = false;
      });
      _focusNode.requestFocus();
      return;
    }
    if (shouldRequestPronunciationMcpRecording(promptInput, attachments)) {
      _inputController.clear();
      _setHomeState(() {
        _pendingAttachments = const [];
        _attachmentDropActive = false;
      });
      _requestPronunciationMcpRecording(promptInput);
      return;
    }
    for (final skill in mentionedSkills) {
      if (!chat.activeSkills.any((existing) => existing.id == skill.id)) {
        chat.activeSkills.add(
          skill.toActiveRef(primary: chat.activeSkills.isEmpty),
        );
      }
    }
    final autoByTasteMode = _uiMode == TasteCodeUIMode.AutoByTaste;
    final pluginMcpMode = _uiMode == TasteCodeUIMode.pluginMcp;
    final featureManagerMode = _uiMode == TasteCodeUIMode.featureManager;
    final mcpConnectMode = _uiMode == TasteCodeUIMode.mcpConnect;
    final explicitAutoByTastePrompt = isAutoByTastelashPrompt(typedInput);
    final projectAutoByTasteActive = _projectAutoByTaste.active;
    final injectBrainstorming = shouldInjectAutoByTasteBrainstormingPrompt(
      AutoByTasteMode: autoByTasteMode,
      chatAutoByTasteBootstrapped: chat.AutoByTasteBootstrapped,
      projectAutoByTasteActive: projectAutoByTasteActive,
      input: promptInput,
      hasAttachments: attachments.isNotEmpty,
    );
    final injectPluginMcpBuilder = shouldInjectPluginMcpBuilderPrompt(
      pluginMcpMode: pluginMcpMode,
      input: promptInput,
      hasAttachments: attachments.isNotEmpty,
    );
    final injectFeatureManager = shouldInjectFeatureManagerPrompt(
      featureManagerMode: featureManagerMode,
      input: promptInput,
      hasAttachments: attachments.isNotEmpty,
    );
    final modeInput = autoByTasteMode
        ? AutoByTasteModePromptForInput(
            promptInput,
            injectBrainstorming: injectBrainstorming,
          )
        : pluginMcpMode
            ? pluginMcpModePromptForInput(
                promptInput,
                injectBuilder: injectPluginMcpBuilder,
              )
            : featureManagerMode
                ? featureManagerModePromptForInput(
                    promptInput,
                    injectFeatureManager: injectFeatureManager,
                  )
                : mcpConnectMode
                    ? mcpConnectModePromptForInput(promptInput)
                    : promptInput;
    final rawInput = composePromptWithAttachments(modeInput, attachments);
    if (injectBrainstorming ||
        injectPluginMcpBuilder ||
        injectFeatureManager ||
        explicitAutoByTastePrompt ||
        ((autoByTasteMode || pluginMcpMode || featureManagerMode) &&
            projectAutoByTasteActive)) {
      chat.AutoByTasteBootstrapped = true;
    }
    await _queueInputForActiveChat(
      input: rawInput,
      displayText: autoByTasteMode
          ? AutoByTasteModeDisplayText(
              promptInput,
              injectedBrainstorming: injectBrainstorming,
            )
          : pluginMcpMode
              ? pluginMcpModeDisplayText(
                  promptInput,
                  injectedBuilder: injectPluginMcpBuilder,
                )
              : featureManagerMode
                  ? featureManagerModeDisplayText(
                      promptInput,
                      injectedFeatureManager: injectFeatureManager,
                    )
                  : mcpConnectMode
                      ? mcpConnectModeDisplayText(promptInput)
                      : promptInput,
      attachments: attachments,
    );
  }

  List<SkillCatalogEntry> _skillsMentionedInInput(String input) {
    final mentions = RegExp(r'(^|\s)@([A-Za-z0-9_.-]+)')
        .allMatches(input)
        .map((match) => _normalizeSkillMentionInput('@${match.group(2) ?? ''}'))
        .where((mention) => mention.isNotEmpty)
        .toSet();
    if (mentions.isEmpty || _skills.isEmpty) {
      return const [];
    }
    return _skills.where((skill) {
      final aliases = <String>{
        _normalizeSkillMention(skill.mentionName),
        _normalizeSkillMention(skill.slug),
        _normalizeSkillMention(skill.name),
        _normalizeSkillMention(skill.id),
      }..remove('');
      return aliases.any(mentions.contains);
    }).toList(growable: false);
  }

  bool _isVllmRoute(ChatModelRoute route) => route.isVllmProviderRoute;

  Future<void> _queueInputForActiveChat({
    required String input,
    required String displayText,
    required List<ChatAttachment> attachments,
    String? steerPromptOverride,
  }) async {
    final chat = _activeChat;
    final routeForInput = chat.modelRoute;
    final queued = QueuedChatInput(
      id: _nextQueuedInputId++,
      input: input,
      displayText: displayText,
      attachments: attachments,
      turnEconomyMode: _turnEconomyMode,
      turnMode: _uiMode.name,
      steerPrompt: steerPromptOverride ?? _steerPromptController.text.trim(),
      thinkingMode: _chatThinkingMode,
      modelRoute: routeForInput,
      inferenceParameters: _isVllmRoute(routeForInput)
          ? <String, double>{'temperature': _vllmTemperature}
          : const <String, double>{},
    );
    _inputController.clear();
    var shouldRunNow = false;
    _setHomeState(() {
      _pluginsPageVisible = false;
      _providerManagerPageVisible = false;
      _settingsPageVisible = false;
      _pendingAttachments = const [];
      _attachmentDropActive = false;
      if (chat.busy) {
        chat.queuedInputs = [...chat.queuedInputs, queued];
        chat.status = '${chat.queuedInputs.length} queued';
      } else {
        // Reserve the chat synchronously before any async backend-chat creation
        // in _runQueuedInputForChat. Without this guard, a double submit can
        // observe chat.busy == false twice and start two runtime turns, leaving
        // one optimistic assistant bubble stuck in Thinking.
        chat.busy = true;
        chat.status = 'starting';
        chat.stopRequested = false;
        shouldRunNow = true;
      }
    });
    _upsertSummaryForChat(chat, notify: true);
    if (!shouldRunNow) {
      _focusNode.requestFocus();
      return;
    }
    await _runQueuedInputForChat(chat, queued, busyReserved: true);
  }

  void _sendQueuedInputAsSteer(QueuedChatInput queued) {
    final chat = _activeChat;
    final queueIndex =
        chat.queuedInputs.indexWhere((item) => item.id == queued.id);
    if (queueIndex < 0) {
      return;
    }
    final steerText = queued.displayText.trim().isNotEmpty
        ? queued.displayText.trim()
        : queued.input.trim();
    if (steerText.isEmpty) {
      return;
    }
    final steerQueued = QueuedChatInput(
      id: queued.id,
      input: '',
      displayText: steerText,
      attachments: const [],
      turnEconomyMode: queued.turnEconomyMode,
      turnMode: queued.turnMode,
      steerPrompt: steerText,
      thinkingMode: queued.thinkingMode,
      modelRoute: queued.modelRoute,
      inferenceParameters: queued.inferenceParameters,
    );
    if (chat.busy) {
      _mutateChatAndSummary(chat, () {
        chat.queuedInputs = chat.queuedInputs
            .where((item) => item.id != queued.id)
            .toList(growable: false);
        chat.status = chat.queuedInputs.isEmpty
            ? 'steer sent'
            : '${chat.queuedInputs.length} queued';
      });
      _recordMessageTrace(
        chat: chat,
        phase: 'queued_steer_sent',
        note: 'inputChars=${steerText.length}',
      );
      _focusNode.requestFocus();
      return;
    }
    _mutateChatAndSummary(chat, () {
      chat.queuedInputs = chat.queuedInputs
          .where((item) => item.id != steerQueued.id)
          .toList(growable: false);
      chat.status = 'steer skipped';
    });
    _focusNode.requestFocus();
  }

  ChatConversation _promoteLocalChatToBackendChat(
    ChatConversation chat, {
    required String localId,
    required String backendId,
    String? title,
    ChatModelRoute? modelRoute,
    DateTime? createdAt,
    ProjectChatHistoryItem? historyItem,
  }) {
    final promoted = ChatConversation(
      id: backendId,
      title: title?.trim().isEmpty ?? true ? chat.title : title!.trim(),
      workspacePath: chat.workspacePath,
      context: chat.context,
      modelRoute:
          modelRoute?.isNotEmpty == true ? modelRoute! : chat.modelRoute,
      status: chat.status,
      activeSkills: chat.activeSkills,
      createdAt: createdAt ?? chat.createdAt,
      hasMoreBefore: chat.hasMoreBefore,
      totalBackendMessages: chat.totalBackendMessages,
    )
      ..queuedInputs = chat.queuedInputs
      ..activeTurnSubscription = chat.activeTurnSubscription
      ..activeTurnDone = chat.activeTurnDone
      ..activeAssistant = chat.activeAssistant
      ..busy = chat.busy
      ..stopRequested = chat.stopRequested
      ..inactiveStreamTextCompacted = chat.inactiveStreamTextCompacted
      ..AutoByTasteBootstrapped = chat.AutoByTasteBootstrapped
      ..contextOverLimitNoticeShown = chat.contextOverLimitNoticeShown
      ..activeInput = chat.activeInput;
    promoted.compactionNoticeKeys.addAll(chat.compactionNoticeKeys);
    promoted.messages.addAll(chat.messages);
    promoted.toolFeed.addAll(chat.toolFeed);
    if (chat.isBodyCompacted) {
      promoted.compactBody();
    } else {
      promoted.markBodyHydrated();
    }

    var promotedWasActive = false;
    _setHomeState(() {
      final index = _chats.indexWhere(
        (item) => canonicalChatHistoryId(item.id) == localId,
      );
      if (index >= 0) {
        _chats[index] = promoted;
      } else {
        _chats.add(promoted);
      }
      _evictOldestInactiveChat();
      if (canonicalChatHistoryId(_activeChatId) == localId) {
        promotedWasActive = true;
        _activeChatId = backendId;
      }
      _removeRunningChatCache(localId);
      _conversationStore.remove(localId);
      _conversationStore.activateHydrated(promoted);
      final workspaceKey = normalizeWorkspacePath(promoted.workspacePath);
      final history = _chatHistoryByWorkspace[workspaceKey] ??
          const <ProjectChatHistoryItem>[];
      final item = historyItem;
      if (item != null &&
          !history.any(
              (entry) => canonicalChatHistoryId(entry.chatId) == backendId)) {
        _chatHistoryByWorkspace[workspaceKey] = [item, ...history];
      }
    });
    _queueNotification('conversationSummaries');
    _queueNotification('activeConversation', chat: promoted);
    if (promotedWasActive) {
      // Promoting the first local turn to its backend conversation id changes
      // the ListView key from `local-*` to the persisted chat id. Flutter then
      // recreates the scrollable at its initial offset (the top). Keep the
      // outgoing-turn auto-follow intent attached and restore the tail on the
      // next frame so sending the first message does not visibly jump upward.
      _conversationAutoScrollAttached = true;
      _scheduleScrollToBottom(immediate: true);
    }
    _persistRunningChatCache(promoted);
    return promoted;
  }

  ChatConversation _adoptBackendChatIdFromTurnEvent(
    ChatConversation chat,
    RuntimeEvent event,
  ) {
    final localId = canonicalChatHistoryId(chat.id);
    if (!localId.startsWith('local-')) {
      return chat;
    }
    final backendId = canonicalChatHistoryId(event.chatId);
    if (backendId.isEmpty || backendId == localId) {
      return chat;
    }
    return _promoteLocalChatToBackendChat(
      chat,
      localId: localId,
      backendId: backendId,
    );
  }

  Future<ChatConversation?> _ensureBackendChatForOutgoingTurn(
    ChatConversation chat,
    QueuedChatInput queued,
  ) async {
    final localId = canonicalChatHistoryId(chat.id);
    if (!localId.startsWith('local-') || !chat.isEmptyOutgoingTurnShell) {
      return chat;
    }

    try {
      final created = await _chatApi.createProjectChat(
        cwd: chat.workspacePath,
        title: queued.input.trim().isEmpty
            ? chat.title
            : previewText(queued.input, max: 72),
        modelRoute:
            queued.modelRoute.isNotEmpty ? queued.modelRoute : chat.modelRoute,
      );
      if (!mounted) {
        return chat;
      }
      final backendId = canonicalChatHistoryId(created.chatId);
      if (backendId.isEmpty || backendId == localId) {
        debugPrint(
          '[TasteCode Chat] createProjectChat returned unusable chat id: $backendId',
        );
        return null;
      }

      return _promoteLocalChatToBackendChat(
        chat,
        localId: localId,
        backendId: backendId,
        title: created.title,
        modelRoute: created.modelRoute,
        createdAt: created.createdAt,
        historyItem: created,
      );
    } catch (error) {
      debugPrint('[TasteCode Chat] failed to create backend chat: $error');
      return null;
    }
  }

  Future<void> _runQueuedInputForChat(
    ChatConversation chat,
    QueuedChatInput queued, {
    bool busyReserved = false,
  }) async {
    final backendChat = await _ensureBackendChatForOutgoingTurn(chat, queued);
    if (backendChat == null) {
      if (!mounted) {
        return;
      }
      QueuedChatInput? nextQueued;
      _activateChatForOutgoingTurn(chat);
      _mutateChatAndSummary(chat, () {
        chat.busy = false;
        if (chat.queuedInputs.isNotEmpty) {
          nextQueued = chat.queuedInputs.first;
          chat.queuedInputs = chat.queuedInputs.skip(1).toList();
          chat.status = chat.queuedInputs.isEmpty
              ? 'retrying queued'
              : '${chat.queuedInputs.length} queued';
        } else {
          chat.status = 'error';
        }
      });
      showTasteCodeToast(
        context,
        'Could not create a backend chat session. Please try again.',
      );
      if (nextQueued != null) {
        unawaited(_runQueuedInputForChat(chat, nextQueued!));
      } else {
        _focusNode.requestFocus();
      }
      return;
    }
    chat = backendChat;
    _activateChatForOutgoingTurn(chat);
    if (chat.busy && !busyReserved) {
      _mutateChatAndSummary(chat, () {
        chat.queuedInputs = [queued, ...chat.queuedInputs];
        chat.status = '${chat.queuedInputs.length} queued';
      });
      return;
    }
    final visibleInput = visibleQueuedInputText(queued);
    final timestamps = timestampsForOutgoingTurn();
    final user = ChatMessage.user(
      visibleInput.isNotEmpty ? visibleInput : 'Steer message sent.',
      startedAt: timestamps.userStartedAt,
      attachments: queued.attachments,
      thinkingMode: queued.thinkingMode,
      hasExplicitThinkingMode: shouldShowChatThinkingModeMenu(
        queued.modelRoute.isNotEmpty ? queued.modelRoute : chat.modelRoute,
        _uiMode,
      ),
    );
    final assistant = ChatMessage.assistant(
      '',
      turnDone: false,
      startedAt: timestamps.assistantStartedAt,
      conversationDisplayMode: _currentConversationDisplayMode(),
      toolCallParser:
          (queued.modelRoute.isNotEmpty ? queued.modelRoute : chat.modelRoute)
              .toolCallParser,
    );
    _mutateChatAndSummary(chat, () {
      chat.busy = true;
      chat.status = 'running';
      chat.stopRequested = false;
      chat.activeTurnSubscription = null;
      chat.activeTurnDone = null;
      chat.activeInput = queued.input;
      chat.inactiveStreamTextCompacted = false;
      chat.contextOverLimitNoticeShown = false;
      chat.compactionNoticeKeys.clear();
      chat.messages.add(user);
      chat.messages.add(assistant);
      chat.activeAssistant = assistant;
      chat.toolFeed.clear();
    });
    _recordMessageTrace(
      chat: chat,
      phase: 'turn_user_appended',
      message: user,
      note: 'inputChars=${visibleInput.length}',
    );
    _recordMessageTrace(
      chat: chat,
      phase: 'turn_assistant_created',
      message: assistant,
    );
    _syncTurnElapsedTimer();
    _startWorkforceSubscription(chat);
    if (_chatIsActive(chat)) {
      _conversationAutoScrollAttached = true;
      _scrollToBottom(immediate: false);
    }

    final done = Completer<void>();
    StreamSubscription<RuntimeEvent>? subscription;
    var receivedTerminalEvent = false;
    try {
      subscription = _streamTurnWithConnectionRetry(chat, queued).listen(
        (event) {
          if (!mounted) {
            return;
          }
          final terminal = event.type == 'done' || event.type == 'error';
          if (terminal) {
            receivedTerminalEvent = true;
            chat = _adoptBackendChatIdFromTurnEvent(chat, event);
          }
          _applyEventToChat(chat, event);
          if (terminal) {
            // Protocol completion is authoritative. Some HTTP proxies and gRPC
            // transports keep the response open after the terminal frame, so
            // update the visible chat state now instead of waiting for the
            // stream runner's finally block. The local subscription is still
            // canceled from finally; clearing the model state here only stops
            // the sidebar/composer/timer from treating this completed turn as
            // live while transport teardown catches up.
            _mutateChatAndSummary(chat, () {
              chat.activeTurnSubscription = null;
              chat.activeTurnDone = null;
              chat.activeInput = '';
              chat.stopRequested = false;
              chat.busy = false;
            });
            _syncTurnElapsedTimer();
          }
          // Protocol completion is authoritative. Some HTTP proxies and gRPC
          // transports keep the response open after the terminal frame, so do
          // not leave the conversation busy while waiting for transport EOF.
          if (terminal && !done.isCompleted) {
            done.complete();
          }
        },
        onError: (Object error, StackTrace stackTrace) {
          if (!done.isCompleted) {
            done.completeError(error, stackTrace);
          }
        },
        onDone: () {
          if (!done.isCompleted) {
            done.complete();
          }
        },
        cancelOnError: true,
      );
      _mutateChatAndSummary(chat, () {
        chat.activeTurnSubscription = subscription;
        chat.activeTurnDone = done;
      });
      if (chat.stopRequested) {
        await subscription.cancel();
        if (!done.isCompleted) {
          done.complete();
        }
      }
      await done.future;
    } catch (error) {
      if (!mounted) {
        return;
      }
      if (chat.stopRequested) {
        return;
      }
      _reportTasteCodeUIError(
        kind: 'turn_stream',
        message: error.toString(),
        chatId: chat.id,
        context: 'streamTurn',
      );
      _flushPendingAssistantText(chat: chat, force: true);
      _mutateChatAndSummary(chat, () {
        final assistant = _ensureAssistantForChat(chat);
        assistant.appendText('\nError: $error');
        _markTurnDoneForChat(chat);
        chat.status = 'error';
      });
      _scrollToBottomIfActive(chat);
    } finally {
      final subscriptionToCancel = subscription;
      if (subscriptionToCancel != null) {
        // Start transport teardown, but do not make visible completion wait on
        // a proxy/client whose cancellation future may itself wait for EOF.
        unawaited(subscriptionToCancel.cancel().catchError((_) {}));
      }
      if (mounted) {
        QueuedChatInput? nextQueued;
        _flushPendingAssistantText(chat: chat, force: true);
        _mutateChatAndSummary(chat, () {
          final stopped = chat.stopRequested;
          chat.activeTurnSubscription = null;
          chat.activeTurnDone = null;
          chat.activeInput = '';
          chat.stopRequested = false;
          chat.busy = false;
          if (stopped) {
            _markChatTurnStopped(chat);
          } else if (!receivedTerminalEvent && chat.status != 'error') {
            final assistant = _ensureAssistantForChat(chat);
            const message =
                'Turn stream ended before the runtime sent completion. The task may be incomplete.';
            if (assistant.text.trim().isEmpty) {
              assistant.setText(message);
            } else {
              assistant.appendText('\n$message\n');
            }
            _markTurnDoneForChat(chat);
            chat.status = 'error';
          } else if (chat.status != 'error') {
            _markTurnDoneForChat(chat);
          }
          if (chat.queuedInputs.isNotEmpty) {
            nextQueued = chat.queuedInputs.first;
            chat.queuedInputs = chat.queuedInputs.skip(1).toList();
            chat.status = chat.queuedInputs.isEmpty
                ? 'running queued'
                : '${chat.queuedInputs.length} queued';
          } else if (chat.status != 'error') {
            chat.status = 'ready';
          }
        });
        // Exit compact mode when the active turn completes so the latest
        // assistant message renders with full detail rather than the
        // compact history card.
        _setHomeState(() {});
        _syncTurnElapsedTimer();
        if (_chatIsActive(chat)) {
          unawaited(_refreshTodos());
        }
        if (nextQueued != null) {
          unawaited(_runQueuedInputForChat(chat, nextQueued!));
        } else {
          final completedRoute = queued.modelRoute.isNotEmpty
              ? queued.modelRoute
              : chat.modelRoute;
          // vLLM/OpenAI-compatible provider streams can finish before the
          // backend display-state projection has caught up. An immediate
          // opportunistic refresh then replaces the just-streamed conversation
          // with a stale/loading projection, which looks like the chat
          // auto-refreshing or reloading. Keep the authoritative streamed state
          // visible; explicit history opens and background-running restores still
          // use display-state refreshes.
          if (!chat.id.startsWith('local-') &&
              !completedRoute.isVllmProviderRoute) {
            unawaited(_refreshChatDisplayState(chat.id));
          }
          if (_chatIsActive(chat)) {
            _focusNode.requestFocus();
          }
        }
      }
    }
  }

  void _activateChatForOutgoingTurn(ChatConversation chat) {
    final chatId = canonicalChatHistoryId(chat.id);
    if (chatId.isEmpty) {
      return;
    }
    final alreadyActive = _chatIsActive(chat) &&
        !_pluginsPageVisible &&
        !_providerManagerPageVisible &&
        !_settingsPageVisible;
    if (alreadyActive) {
      return;
    }
    _setHomeState(() {
      _pluginsPageVisible = false;
      _providerManagerPageVisible = false;
      _settingsPageVisible = false;
      final existingIndex = _chats.indexWhere(
        (candidate) => canonicalChatHistoryId(candidate.id) == chatId,
      );
      if (existingIndex >= 0) {
        _chats[existingIndex] = chat;
      } else {
        _chats.add(chat);
      }
      _evictOldestInactiveChat();
      _activeChatId = chatId;
      _conversationStore.activateHydrated(chat);
    });
    _queueNotification('conversationSummaries');
    _queueNotification('activeConversation');
  }

  Future<void> _reattachRunningChatStream(
    ChatConversation chat, {
    int afterSeq = 0,
  }) async {
    final chatId = canonicalChatHistoryId(chat.id);
    if (chatId.isEmpty ||
        chat.activeTurnSubscription != null ||
        chat.activeTurnDone != null ||
        !chat.hasLiveWork ||
        !_reattachingRunningChatIds.add(chatId)) {
      return;
    }
    final queued = QueuedChatInput(
      id: _nextQueuedInputId++,
      input: '',
      displayText: '',
      attachments: const [],
      turnEconomyMode: '',
      turnMode: '',
      steerPrompt: '',
      thinkingMode: _chatThinkingMode,
      modelRoute: chat.modelRoute,
      inferenceParameters: chat.modelRoute.isVllmProviderRoute
          ? <String, double>{'temperature': _vllmTemperature}
          : const <String, double>{},
    );
    final done = Completer<void>();
    StreamSubscription<RuntimeEvent>? subscription;
    var receivedTerminalEvent = false;
    try {
      subscription = _streamTurnWithConnectionRetry(
        chat,
        queued,
        initialResume: true,
        initialAfterSeq: afterSeq,
      ).listen(
        (event) {
          if (!mounted) {
            return;
          }
          final terminal = event.type == 'done' || event.type == 'error';
          if (terminal) {
            receivedTerminalEvent = true;
            chat = _adoptBackendChatIdFromTurnEvent(chat, event);
          }
          _applyEventToChat(chat, event);
          if (terminal) {
            _mutateChatAndSummary(chat, () {
              chat.activeTurnSubscription = null;
              chat.activeTurnDone = null;
              chat.activeInput = '';
              chat.stopRequested = false;
              chat.busy = false;
            });
            _syncTurnElapsedTimer();
          }
          if (terminal && !done.isCompleted) {
            done.complete();
          }
        },
        onError: (Object error, StackTrace stackTrace) {
          if (!done.isCompleted) {
            done.completeError(error, stackTrace);
          }
        },
        onDone: () {
          if (!done.isCompleted) {
            done.complete();
          }
        },
        cancelOnError: true,
      );
      _mutateChatAndSummary(chat, () {
        chat.activeTurnSubscription = subscription;
        chat.activeTurnDone = done;
        chat.busy = true;
        if (chat.status.trim().isEmpty ||
            chat.status == currentHydrationStatus) {
          chat.status = 'reconnecting live';
        }
      });
      _syncTurnElapsedTimer();
      await done.future;
    } catch (error) {
      if (!mounted || chat.stopRequested) {
        return;
      }
      _reportTasteCodeUIError(
        kind: 'turn_stream_reattach',
        message: error.toString(),
        chatId: chat.id,
        context: 'reattachRunningChatStream',
      );
      _flushPendingAssistantText(chat: chat, force: true);
      _mutateChatAndSummary(chat, () {
        final assistant = _ensureAssistantForChat(chat);
        const prefix = 'Could not reattach to the running turn stream.';
        assistant.appendText('\n$prefix $error');
        _markTurnDoneForChat(chat);
        chat.status = 'error';
      });
    } finally {
      _reattachingRunningChatIds.remove(chatId);
      final subscriptionToCancel = subscription;
      if (subscriptionToCancel != null) {
        unawaited(subscriptionToCancel.cancel().catchError((_) {}));
      }
      if (mounted) {
        _flushPendingAssistantText(chat: chat, force: true);
        _mutateChatAndSummary(chat, () {
          final stopped = chat.stopRequested;
          chat.activeTurnSubscription = null;
          chat.activeTurnDone = null;
          chat.activeInput = '';
          chat.stopRequested = false;
          chat.busy = false;
          if (stopped) {
            _markChatTurnStopped(chat);
          } else if (!receivedTerminalEvent && chat.status != 'error') {
            chat.status = 'ready';
          } else if (chat.status != 'error') {
            _markTurnDoneForChat(chat);
            chat.status = 'ready';
          }
        });
        _syncTurnElapsedTimer();
        _queueNotification('conversationSummaries');
        if (_chatIsActive(chat)) {
          _queueNotification('activeConversation', chat: chat);
          _focusNode.requestFocus();
        }
      }
    }
  }

  Stream<RuntimeEvent> _streamTurnWithConnectionRetry(
    ChatConversation chat,
    QueuedChatInput queued, {
    bool initialResume = false,
    int initialAfterSeq = 0,
  }) async* {
    const maxAttempts = 10;
    var attempt = 0;
    var lastSeq = initialAfterSeq;
    var resume = initialResume || initialAfterSeq > 0;
    while (true) {
      var receivedEvent = false;
      var receivedTerminalEvent = false;
      try {
        final promptForRuntime = resume || queued.input.trim().isEmpty
            ? ''
            : await _promptForRuntimeTurn(chat, queued.input);
        await for (final event in _turnApi.streamTurn(
          promptForRuntime,
          chatId: chat.id,
          workspaceRoot: chat.workspacePath,
          modelRoute: queued.modelRoute.isNotEmpty
              ? queued.modelRoute
              : chat.modelRoute,
          attachments: queued.attachments,
          turnEconomyMode: queued.turnEconomyMode,
          turnMode: queued.turnMode,
          steerPrompt: queued.steerPrompt,
          thinkingMode: queued.thinkingMode,
          inferenceParameters: queued.inferenceParameters,
          resume: resume,
          afterSeq: lastSeq,
        )) {
          if (!receivedEvent) {
            _recordMessageTrace(
              chat: chat,
              phase: 'stream_first_event',
              event: event,
              note: 'resume=$resume afterSeq=$lastSeq',
            );
          }
          receivedEvent = true;
          final seq = event.seq;
          if (seq > 0) {
            if (seq <= lastSeq) {
              continue;
            }
            lastSeq = seq;
          }
          if (event.type == 'done' || event.type == 'error') {
            receivedTerminalEvent = true;
            _recordMessageTrace(
              chat: chat,
              phase: 'stream_terminal_event',
              event: event,
              message: chat.activeAssistant,
              note: 'type=${event.type} lastSeq=$lastSeq',
            );
          }
          if (!_serverOnline) {
            _markServerOnline();
          }
          yield event;
          if (event.type == 'done' || event.type == 'error') {
            // A terminal protocol frame ends this logical turn even if the
            // underlying response stream never sends EOF.
            return;
          }
        }
        if (receivedTerminalEvent || chat.stopRequested) {
          return;
        }
        if (attempt >= maxAttempts - 1) {
          throw StateError(
            'Turn stream ended before the runtime sent completion.',
          );
        }
        attempt += 1;
        resume = receivedEvent || lastSeq > 0 || resume;
        _markServerOffline(StateError('turn stream closed'));
        _diagnosticsProbe.recordConnectAttempt(attempt, maxAttempts);
        if (mounted) {
          _mutateChatAndSummary(chat, () {
            chat.status = 'reconnecting live $attempt/$maxAttempts';
            if (_chatIsActive(chat)) {
              _status = 'reconnecting';
            }
          });
        }
        await _waitForServerReconnect(attempt);
      } catch (error) {
        if (chat.stopRequested ||
            !isTasteCodeConnectionError(error) ||
            attempt >= maxAttempts - 1) {
          rethrow;
        }
        attempt += 1;
        resume = receivedEvent || lastSeq > 0 || resume;
        _markServerOffline(error);
        _diagnosticsProbe.recordConnectAttempt(attempt, maxAttempts);
        if (mounted) {
          _mutateChatAndSummary(chat, () {
            chat.status = resume
                ? 'reconnecting live $attempt/$maxAttempts'
                : 'reconnecting $attempt/$maxAttempts';
            if (_chatIsActive(chat)) {
              _status = 'reconnecting';
            }
          });
        }
        await _waitForServerReconnect(attempt);
      }
    }
  }

  Future<String> _promptForRuntimeTurn(
    ChatConversation chat,
    String prompt,
  ) async {
    final activeSkills = List<ActiveSkillRef>.from(chat.activeSkills);
    if (activeSkills.isEmpty) {
      return prompt;
    }
    final details = <String, String>{};
    for (final skill in activeSkills) {
      try {
        details[skill.id] = (await _api.fetchSkill(
          skill.id,
          cwd: chat.workspacePath,
        ))
            .markdown;
      } catch (_) {
        details[skill.id] = '';
      }
    }
    return composeSkillPrompt(
      userPrompt: prompt,
      skills: activeSkills,
      details: details,
    );
  }

  Future<void> _waitForServerReconnect(int attempt) async {
    final baseDelay =
        Duration(milliseconds: math.min(1000 * attempt * attempt, 5000));
    await Future<void>.delayed(baseDelay);
    for (var probe = 0; probe < 6; probe += 1) {
      if (!mounted) {
        return;
      }
      try {
        final session = await _api.fetchSession();
        if (!mounted) {
          return;
        }
        _markServerOnline(session);
        return;
      } catch (error) {
        _tryAdminLoginOnAuthError(error);
        _markServerOffline(error);
        await Future<void>.delayed(const Duration(seconds: 1));
      }
    }
  }
}
