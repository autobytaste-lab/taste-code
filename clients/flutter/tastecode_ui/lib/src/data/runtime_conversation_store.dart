// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of 'runtime_models.dart';

class ConversationStore {
  ConversationStore({
    this.cachePolicy = const ConversationDetailCachePolicy(
      maxHydratedInactive: 1,
    ),
  });

  final ConversationDetailCachePolicy cachePolicy;
  final summaries = <String, ConversationSummary>{};
  final _details = <String, ConversationDetail>{};
  String activeChatId = '';
  int _detailEvictionCount = 0;
  int _inactiveStreamTextCharsReceived = 0;
  int _inactiveStreamTextCharsRetained = 0;
  final _protectedDetailIds = <String>{};

  int get cachedSummaryCount => summaries.length;

  int get hydratedDetailCount => _details.length;

  int get detailEvictionCount => _detailEvictionCount;

  int get inactiveStreamTextCharsReceived => _inactiveStreamTextCharsReceived;

  int get inactiveStreamTextCharsRetained => _inactiveStreamTextCharsRetained;

  Set<String> get protectedDetailIds => Set.unmodifiable(_protectedDetailIds);

  ConversationDetail? detailFor(String chatId) =>
      _details[canonicalChatHistoryId(chatId)];

  ConversationSummary? summaryFor(String chatId) =>
      summaries[canonicalChatHistoryId(chatId)];

  void upsertSummary(ConversationSummary summary) {
    final canonical = canonicalChatHistoryId(summary.chatId);
    if (canonical.isEmpty) {
      return;
    }
    summaries[canonical] = summary.copyWith(chatId: canonical);
  }

  void upsertIncrementalChatSummary(
    ChatConversation chat, {
    required bool active,
    required bool hydrated,
  }) {
    final chatId = canonicalChatHistoryId(chat.id);
    if (chatId.isEmpty) {
      return;
    }
    final previous = summaries[chatId];
    if (previous == null) {
      summaries[chatId] = ConversationSummary.fromChat(
        chat,
        active: active,
      ).copyWith(chatId: chatId, hydrated: hydrated);
      return;
    }

    final latestMessage = chat.messages.isEmpty ? null : chat.messages.last;
    final latestPreviewSource = latestMessage == null
        ? ''
        : chatMessagePreviewSource(latestMessage).trim();
    final preview = latestPreviewSource.isEmpty
        ? (chat.busy ? chat.status : previous.preview)
        : previewText(latestPreviewSource, max: 140);
    final runningToolCount = chat.toolFeed.isNotEmpty
        ? chat.toolFeed.length
        : latestMessage?.tools.length ?? previous.toolCount;
    final hasRunningTool = chat.toolFeed.any((tool) => tool.running) ||
        (latestMessage?.tools.values.toList().any((tool) => tool.running) ??
            false);
    final terminalStatus = isTerminalConversationStatus(chat.status);
    final nextUpdatedAt = _nextIncrementalSummaryUpdatedAt(
      previous: previous,
      chat: chat,
      latestPreviewSource: latestPreviewSource,
    );
    summaries[chatId] = previous.copyWith(
      chatId: chatId,
      title: conversationSummaryTitleAfterChatUpdate(previous, chat),
      workspacePath: chat.workspacePath,
      preview: preview,
      messageCount: chat.messages.length,
      toolCount: math.max(previous.toolCount, runningToolCount),
      active: active,
      running: !terminalStatus && (chat.hasLiveWork || hasRunningTool),
      waiting: chat.status == 'waiting',
      status: chat.status,
      modelRoute: chat.modelRoute,
      hydrated: hydrated,
      updatedAt: nextUpdatedAt,
    );
  }

  DateTime _nextIncrementalSummaryUpdatedAt({
    required ConversationSummary previous,
    required ChatConversation chat,
    required String latestPreviewSource,
  }) {
    // Status, running/waiting flags, tool progress, hydration state, and live
    // assistant preview text are visual refreshes. They should not make an
    // existing row jump to the top of the timestamp-sorted sidebar on every
    // polling/SSE update. Advance the activity timestamp only when the user has
    // actually added another turn/message to the conversation.
    if (chat.messages.length <= previous.messageCount) {
      return previous.updatedAt;
    }

    final latestMessage = chat.messages.isEmpty ? null : chat.messages.last;
    if (latestMessage == null || latestMessage.role != MessageRole.user) {
      return previous.updatedAt;
    }

    if (latestPreviewSource.isEmpty) {
      return previous.updatedAt;
    }

    final chatUpdatedAt = chat.updatedAt;
    if (chatUpdatedAt.isBefore(previous.updatedAt)) {
      return previous.updatedAt;
    }
    return chatUpdatedAt;
  }

  ConversationSummary _summaryForHydratedChat(
    ChatConversation chat, {
    required bool active,
    required bool hydrated,
    int originalMessageCount = 0,
  }) {
    final chatId = canonicalChatHistoryId(chat.id);
    final previous = summaries[chatId];
    return ConversationSummary.fromChat(chat, active: active).copyWith(
      chatId: chatId,
      hydrated: hydrated,
      messageCount: originalMessageCount > chat.messages.length
          ? originalMessageCount
          : chat.messages.length,
      // Hydrating/selecting a saved history item is a read action, not new chat
      // activity. Keep the summary timestamps that came from the history index
      // so sidebar ordering stays stable when the user clicks a chat.
      createdAt: previous?.createdAt,
      updatedAt: previous?.updatedAt,
    );
  }

  void activateHydrated(ChatConversation chat) {
    final chatId = canonicalChatHistoryId(chat.id);
    activeChatId = chatId;
    _details[chatId] = ConversationDetail(chat: chat);
    summaries[chatId] = _summaryForHydratedChat(
      chat,
      active: true,
      hydrated: true,
    );
    _markInactiveSummaries();
    _compactInactiveDetailsIfNeeded();
  }

  /// Selects a conversation summary while its detail is still hydrating.
  /// This keeps active flags consistent without incorrectly caching a loading
  /// placeholder as a fully hydrated conversation. By default, any stale
  /// hydrated body is dropped so the UI cannot render an old transcript while
  /// the backend fetch is in flight.
  ///
  /// Running background chats are the exception: their cached detail is the
  /// live display state the user expects to see immediately after selecting the
  /// sidebar row. Callers can preserve that detail while a refresh/hydration is
  /// in flight, avoiding a temporary empty/loading conversation that hides the
  /// still-running assistant turn.
  void activate(String chatId, {bool preserveHydratedDetail = false}) {
    final canonical = canonicalChatHistoryId(chatId);
    if (canonical.isEmpty) {
      return;
    }
    activeChatId = canonical;
    if (!preserveHydratedDetail) {
      _details.remove(canonical);
    }
    for (final entry in summaries.entries.toList()) {
      final active = entry.key == canonical;
      final hydrated = active
          ? preserveHydratedDetail && _details.containsKey(canonical)
          : entry.value.hydrated;
      if (entry.value.active != active || entry.value.hydrated != hydrated) {
        summaries[entry.key] = entry.value.copyWith(
          active: active,
          hydrated: hydrated,
        );
      }
    }
  }

  /// Activates a conversation without updating its [ConversationSummary.updatedAt]
  /// timestamp. Unlike [activate], this is a no-op when the chat is already
  /// active, so it can be called freely during list rebuilds without causing
  /// unnecessary widget repaints.
  void activateKeepingTimestamp(String chatId,
      {bool preserveHydratedDetail = false}) {
    final canonical = canonicalChatHistoryId(chatId);
    if (canonical.isEmpty) {
      return;
    }
    // Only proceed if the active chat has changed – avoids unnecessary rebuilds.
    if (canonicalChatHistoryId(activeChatId) == canonical) {
      return;
    }
    activeChatId = canonical;
    if (!preserveHydratedDetail) {
      _details.remove(canonical);
    }
    for (final entry in summaries.entries.toList()) {
      final active = entry.key == canonical;
      final hydrated = active
          ? preserveHydratedDetail && _details.containsKey(canonical)
          : entry.value.hydrated;
      if (entry.value.active != active || entry.value.hydrated != hydrated) {
        summaries[entry.key] = entry.value.copyWith(
          active: active,
          hydrated: hydrated,
        );
      }
    }
  }

  void hydrate(ConversationDetail detail) {
    final chatId = canonicalChatHistoryId(detail.chat.id);
    activeChatId = chatId;
    _details[chatId] = detail.markAccessed();
    summaries[chatId] = _summaryForHydratedChat(
      detail.chat,
      active: true,
      hydrated: true,
      originalMessageCount: detail.originalMessageCount,
    );
    _markInactiveSummaries();
    _compactInactiveDetailsIfNeeded();
  }

  void cacheHydratedDetail(ConversationDetail detail) {
    final chatId = canonicalChatHistoryId(detail.chat.id);
    _details[chatId] = detail.markAccessed();
    summaries[chatId] = _summaryForHydratedChat(
      detail.chat,
      active: chatId == canonicalChatHistoryId(activeChatId),
      hydrated: true,
      originalMessageCount: detail.originalMessageCount,
    );
    _markInactiveSummaries();
    _compactInactiveDetailsIfNeeded();
  }

  void enforceCachePressure({
    required String activeChatId,
    required bool highPressure,
    Set<String> protectedChatIds = const {},
  }) {
    setProtectedDetails(protectedChatIds);
    if (!highPressure) {
      return;
    }
    this.activeChatId = canonicalChatHistoryId(activeChatId);
    _compactInactiveDetailsIfNeeded();
  }

  void setProtectedDetails(Set<String> chatIds) {
    _protectedDetailIds
      ..clear()
      ..addAll(chatIds.map(canonicalChatHistoryId).where(
            (chatId) => chatId.isNotEmpty,
          ));
  }

  void applyBackgroundText(
    String chatId,
    String text, {
    bool? running,
    bool? waiting,
    String? status,
    bool? active,
    bool? hydrated,
  }) {
    final canonical = canonicalChatHistoryId(chatId);
    final current = summaries[canonical] ??
        ConversationSummary(chatId: canonical, title: 'Chat history');
    summaries[canonical] = current.applyBackgroundText(text).copyWith(
          chatId: canonical,
          running: running ?? true,
          waiting: waiting ?? current.waiting,
          status: status ?? current.status,
          active: active ?? canonical == canonicalChatHistoryId(activeChatId),
          hydrated: hydrated ?? _details.containsKey(canonical),
        );
  }

  void recordInactiveStreamTextRetention({
    required int receivedChars,
    required int retainedChars,
  }) {
    if (receivedChars <= 0 && retainedChars <= 0) {
      return;
    }
    _inactiveStreamTextCharsReceived += receivedChars < 0 ? 0 : receivedChars;
    _inactiveStreamTextCharsRetained += retainedChars < 0 ? 0 : retainedChars;
  }

  void reduceInactiveEvent({
    required String chatId,
    required RuntimeEvent event,
  }) {
    final canonical = canonicalChatHistoryId(chatId);
    if (canonical.isEmpty) {
      return;
    }
    final current = summaries[canonical] ??
        ConversationSummary(chatId: canonical, title: 'Chat history');
    final eventType = event.type.trim().toLowerCase();
    final isError = eventType == 'error' || event.error.trim().isNotEmpty;
    final isDone = eventType == 'done' ||
        eventType == 'completed' ||
        eventType == 'complete' ||
        isTerminalConversationStatus(event.status);
    final textChars = event.text.length;
    final reasoningChars = _string(event.data['reasoning']).length;
    final streamedChars = textChars + reasoningChars;
    final hasStreamedText = streamedChars > 0;

    if (hasStreamedText) {
      recordInactiveStreamTextRetention(
        receivedChars: streamedChars,
        retainedChars: 0,
      );
    }

    final eventStatus = event.status.trim();
    final nextStatus = isError
        ? 'failed'
        : isDone
            ? (eventStatus.isEmpty ? 'completed' : eventStatus)
            : eventStatus.isEmpty
                ? (hasStreamedText
                    ? 'running'
                    : (current.status.trim().isEmpty
                        ? 'running'
                        : current.status))
                : eventStatus;

    summaries[canonical] = current.copyWith(
      chatId: canonical,
      status: nextStatus,
      running: isError || isDone ? false : true,
      waiting: nextStatus == 'waiting',
      hasUnread: true,
      hasError: current.hasError || isError,
      active: false,
      hydrated: _details.containsKey(canonical),
    );
  }

  void markOpened(String chatId) {
    final canonical = canonicalChatHistoryId(chatId);
    if (canonical.isEmpty) {
      return;
    }
    activeChatId = canonical;
    for (final entry in summaries.entries.toList()) {
      final isActive = entry.key == canonical;
      summaries[entry.key] = entry.value.copyWith(
        active: isActive,
        hasUnread: isActive ? false : entry.value.hasUnread,
      );
    }
  }

  void compact(String chatId) {
    final canonical = canonicalChatHistoryId(chatId);
    if (canonical == canonicalChatHistoryId(activeChatId) ||
        _isProtectedDetail(canonical)) {
      return;
    }
    final removed = _details.remove(canonical) != null;
    if (removed) {
      _detailEvictionCount += 1;
    }
    final summary = summaries[canonical];
    if (summary != null) {
      summaries[canonical] = summary.copyWith(hydrated: false, active: false);
    }
  }

  void remove(String chatId) {
    final canonical = canonicalChatHistoryId(chatId);
    _details.remove(canonical);
    summaries.remove(canonical);
    if (canonicalChatHistoryId(activeChatId) == canonical) {
      activeChatId = '';
    }
  }

  void clear() {
    _details.clear();
    summaries.clear();
    activeChatId = '';
    _detailEvictionCount = 0;
    _inactiveStreamTextCharsReceived = 0;
    _inactiveStreamTextCharsRetained = 0;
    _protectedDetailIds.clear();
  }

  void _markInactiveSummaries() {
    final active = canonicalChatHistoryId(activeChatId);
    for (final entry in summaries.entries.toList()) {
      if (entry.key != active && entry.value.active) {
        summaries[entry.key] = entry.value.copyWith(active: false);
      }
    }
  }

  void _compactInactiveDetailsIfNeeded() {
    final evictableInactive = _details.values
        .where((detail) =>
            canonicalChatHistoryId(detail.chat.id) !=
                canonicalChatHistoryId(activeChatId) &&
            !_isProtectedDetail(detail.chat.id))
        .toList()
      ..sort((a, b) => _compareEvictionPriority(a, b));
    final excess = evictableInactive.length - cachePolicy.maxHydratedInactive;
    if (excess <= 0) {
      return;
    }
    for (final detail in evictableInactive.take(excess)) {
      compact(detail.chat.id);
    }
  }

  bool _isProtectedDetail(String chatId) {
    final canonical = canonicalChatHistoryId(chatId);
    if (_protectedDetailIds.contains(canonical)) {
      return true;
    }
    final detail = _details[canonical];
    final chat = detail?.chat;
    final summary = summaries[canonical];
    if (chat != null) {
      if (chat.hasLiveWork) {
        return true;
      }
      if (_isWaitingStatus(chat.status)) {
        return true;
      }
      if (chat.activeAssistant?.asks.isNotEmpty == true) {
        return true;
      }
    }
    return summary?.running == true ||
        summary?.waiting == true ||
        _isWaitingStatus(summary?.status ?? '');
  }

  int _compareEvictionPriority(ConversationDetail a, ConversationDetail b) {
    final byCompletion = _evictionCompletionRank(a.chat)
        .compareTo(_evictionCompletionRank(b.chat));
    if (byCompletion != 0) {
      return byCompletion;
    }
    final bySize =
        _retainedTextChars(b.chat).compareTo(_retainedTextChars(a.chat));
    if (bySize != 0) {
      return bySize;
    }
    return a.lastAccessedAt.compareTo(b.lastAccessedAt);
  }

  int _retainedTextChars(ChatConversation chat) {
    var total = 0;
    for (final message in chat.messages) {
      total += message.text.length + message.reasoningText.length;
    }
    return total;
  }

  int _evictionCompletionRank(ChatConversation chat) {
    return isTerminalConversationStatus(chat.status) ? 0 : 1;
  }

  bool _isWaitingStatus(String status) {
    final normalized = status.trim().toLowerCase();
    return normalized == 'waiting' ||
        normalized == 'waiting for answer' ||
        normalized == 'waiting for approval' ||
        normalized == 'waiting for permission' ||
        normalized.contains('waiting');
  }
}

ConversationDetail mergeHydratedResumeDetail({
  required ChatConversation existing,
  required ConversationDetail hydrated,
}) {
  final merged = hydrated.chat;
  final byKey = <String, ChatMessage>{};

  String keyFor(ChatMessage message) {
    final id = message.id.trim();
    if (id.isNotEmpty) return 'id:$id';
    if (message.seq > 0) return 'seq:${message.seq}:${message.role.name}';
    final created = message.startedAt.toIso8601String();
    return 'hash:${message.role.name}:$created:${message.text.hashCode}';
  }

  for (final message in merged.messages) {
    byKey[keyFor(message)] = message;
  }
  for (final message in existing.messages) {
    final key = keyFor(message);
    final hydratedMessage = byKey[key];
    if (hydratedMessage == null) {
      byKey[key] = message;
      continue;
    }
    if (message.text.length >= hydratedMessage.text.length ||
        message.tools.isNotEmpty ||
        !message.turnDone ||
        existing.hasLiveWork ||
        existing.busy) {
      byKey[key] = message;
    }
  }

  final messages = byKey.values.toList();
  messages.sort(compareChatMessagesForDisplayOrder);

  merged.messages
    ..clear()
    ..addAll(messages);
  merged
    ..activeSkills = existing.activeSkills
    ..queuedInputs = existing.queuedInputs
    ..activeTurnSubscription = existing.activeTurnSubscription
    ..activeTurnDone = existing.activeTurnDone
    ..stopRequested = existing.stopRequested
    ..activeInput = existing.activeInput
    ..AutoByTasteBootstrapped =
        existing.AutoByTasteBootstrapped || merged.AutoByTasteBootstrapped;

  if (existing.hasLiveWork || existing.busy) {
    merged
      ..busy = true
      ..status =
          existing.status.trim().isEmpty ? merged.status : existing.status
      ..activeAssistant = existing.activeAssistant ?? merged.activeAssistant;
  }

  clearChatHydrationFailureState(
    merged,
    resumedStatus: merged.busy ? merged.status : 'ready',
  );

  return ConversationDetail(
    chat: merged,
    hydratedThrough: hydrated.hydratedThrough,
    hydratedThroughSeq: hydrated.hydratedThroughSeq,
    originalMessageCount: hydrated.originalMessageCount,
    isFullyLoaded: hydrated.isFullyLoaded,
    lastAccessedAt: hydrated.lastAccessedAt,
  );
}
