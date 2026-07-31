// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of 'runtime_models.dart';

class ChatDisplayState {
  ChatDisplayState({
    required String chatId,
    this.workspaceRoot = '',
    this.status = 'ready',
    this.running = false,
    this.loadedThroughSeq = 0,
    List<ProjectChatMessage> messages = const [],
    this.activeTurn,
    this.retainedByBackend = false,
    this.truncated = false,
    this.omittedMessages = 0,
    this.modelRoute = ChatModelRoute.empty,
    this.context,
    ChatDisplayStateMetrics? metrics,
  })  : chatId = canonicalChatHistoryId(chatId),
        messages = List<ProjectChatMessage>.unmodifiable(messages),
        metrics = metrics ?? ChatDisplayStateMetrics.empty;

  factory ChatDisplayState.fromJson(Map<String, dynamic> json) {
    final activeTurnJson = _jsonMap(json['activeTurn'] ?? json['active_turn']);
    final contextJson = _jsonMap(json['context']);
    return ChatDisplayState(
      chatId: _string(json['chatId']),
      workspaceRoot: _string(json['workspaceRoot'] ?? json['workspace_root']),
      status: _string(json['status'], fallback: 'ready'),
      running: _bool(json['running']),
      loadedThroughSeq:
          _int(json['loadedThroughSeq'] ?? json['loaded_through_seq']),
      messages: _list(json['messages'])
          .map((item) => ProjectChatMessage.fromJson(_jsonMap(item)))
          .where((message) => message.hasDisplayContent)
          .toList(),
      activeTurn: activeTurnJson.isEmpty
          ? null
          : ChatDisplayTurnState.fromJson(activeTurnJson),
      retainedByBackend:
          _bool(json['retainedByBackend'] ?? json['retained_by_backend']),
      truncated: _bool(json['truncated']),
      omittedMessages:
          _int(json['omittedMessages'] ?? json['omitted_messages']),
      modelRoute: ChatModelRoute.fromJson(json),
      context:
          contextJson.isEmpty ? null : RuntimeContext.fromJson(contextJson),
      metrics: ChatDisplayStateMetrics.fromJson(_jsonMap(json['metrics'])),
    );
  }

  final String chatId;
  final String workspaceRoot;
  final String status;
  final bool running;
  final int loadedThroughSeq;
  final List<ProjectChatMessage> messages;
  final ChatDisplayTurnState? activeTurn;
  final bool retainedByBackend;
  final bool truncated;
  final int omittedMessages;
  final ChatModelRoute modelRoute;
  final RuntimeContext? context;
  final ChatDisplayStateMetrics metrics;

  bool get hasActiveTurn => activeTurn != null;

  ChatConversation toChatConversation({
    String title = 'Chat history',
    List<ActiveSkillRef> activeSkills = const [],
    RuntimeContext? fallbackContext,
    String fallbackWorkspacePath = '',
  }) {
    final conversation = ProjectChatConversation(
      chatId: chatId,
      title: title,
      messages: messages,
      activeSkills: activeSkills,
      modelRoute: modelRoute,
      loadedThroughSeq: loadedThroughSeq,
      totalMessages: metrics.messageCount > 0
          ? metrics.messageCount
          : omittedMessages + messages.length,
      hasMoreBefore: truncated || omittedMessages > 0,
    ).toChatConversation(
      context: context ?? fallbackContext,
      workspacePath:
          workspaceRoot.trim().isEmpty ? fallbackWorkspacePath : workspaceRoot,
    );
    conversation.status = status;
    conversation.busy = running;
    final activeTurnState = activeTurn;
    final active = (running || activeTurnState?.closed == true)
        ? activeTurnState?.toChatMessage(
            fallbackDisplayMode: _conversationDisplayModeForRoute(modelRoute),
          )
        : null;
    final shouldTrackAsActive = running && active?.turnDone == false;
    if (active != null &&
        (active.text.trim().isNotEmpty ||
            active.reasoningText.trim().isNotEmpty ||
            active.tools.isNotEmpty ||
            active.asks.isNotEmpty ||
            active.activity.trim().isNotEmpty)) {
      final persistedActive = _matchingPersistedActiveAssistant(
        conversation.messages,
        active,
      );
      if (persistedActive != null) {
        final mergedIntoPersisted = _mergeActiveTurnIntoPersistedAssistant(
          active: active,
          persisted: persistedActive,
        );
        if (mergedIntoPersisted) {
          if (shouldTrackAsActive) {
            conversation.activeAssistant = persistedActive;
          }
        } else if (_mergeClosedActiveTurnIntoPersistedAssistant(
          active: active,
          persisted: persistedActive,
        )) {
          if (shouldTrackAsActive) {
            conversation.activeAssistant = persistedActive;
          }
        } else if (_activeTurnShouldReplacePersistedAssistant(
          active: active,
          persisted: persistedActive,
        )) {
          _adoptPersistedAssistantIdentityForActiveTurn(
            active: active,
            persisted: persistedActive,
          );
          final index = conversation.messages.indexWhere(
            (message) => identical(message, persistedActive),
          );
          if (index >= 0) {
            conversation.messages[index] = active;
          }
          if (shouldTrackAsActive) {
            conversation.activeAssistant = active;
          }
        } else {
          if (shouldTrackAsActive) {
            conversation.activeAssistant = persistedActive;
          }
        }
      } else {
        if (shouldTrackAsActive) {
          conversation.activeAssistant = active;
        }
        _normalizeUnmatchedActiveTurnSeqForDisplay(
          conversation.messages,
          active,
        );
        insertChatMessageInDisplayOrder(conversation.messages, active);
      }
    }
    if (!running) {
      _finishRunningToolsInCompletedDisplayState(conversation);
    }
    return conversation;
  }
}

void _finishRunningToolsInCompletedDisplayState(ChatConversation conversation) {
  conversation.activeAssistant = null;
  for (final message in conversation.messages) {
    if (message.role == MessageRole.assistant) {
      message.markTurnDone();
    }
  }
  for (var i = 0; i < conversation.toolFeed.length; i += 1) {
    final tool = conversation.toolFeed[i];
    if (tool.running) {
      conversation.toolFeed[i] = tool.copyWith(running: false);
    }
  }
}

ChatMessage? _matchingPersistedActiveAssistant(
  List<ChatMessage> messages,
  ChatMessage active,
) {
  var inspectedLatestAssistant = false;
  var sawNewerMessage = false;
  for (final message in messages.reversed) {
    if (message.role != MessageRole.assistant) {
      sawNewerMessage = true;
      continue;
    }
    if (active.seq > 0 && message.seq == active.seq) {
      // Active display-state seqs are not always persisted message seqs. When
      // the active turn has no stable id and there are newer persisted messages,
      // this seq can be only an event seq that happens to collide with an older
      // assistant row. Do not bind the current live projection to that older row;
      // otherwise reopening a background-running chat can put a previous
      // assistant/tool transcript below or mixed with the current live turn.
      if (active.id.trim().isEmpty &&
          (sawNewerMessage ||
              _statusOnlyActiveTurnWouldReopenSubstantiveAssistant(
                active: active,
                persisted: message,
              ))) {
        inspectedLatestAssistant = true;
        sawNewerMessage = true;
        continue;
      }
      return message;
    }
    if (active.id.trim().isNotEmpty &&
        message.id.trim().isNotEmpty &&
        message.id == active.id) {
      return message;
    }
    // Current backend display-state activeTurn payloads carry the turn/event seq,
    // not always the persisted assistant message seq/id. When a chat kept
    // running in the background is reopened, the messages window can contain
    // the persisted assistant row while activeTurn contains a fresher projection
    // for that same row with no stable message id. Bind that projection to the
    // latest persisted assistant only. This keeps the active spinner/live text
    // on the original row instead of inserting a duplicate assistant message at
    // the bottom or ordering it by an event seq that is not a message seq.
    if (!inspectedLatestAssistant &&
        !sawNewerMessage &&
        active.id.trim().isEmpty &&
        _activeTurnProjectionMatchesLatestPersistedAssistant(
          active: active,
          persisted: message,
        )) {
      return message;
    }
    // Text-only matching is only a last-resort compatibility fallback for
    // running display-state payloads that predate stable seq/id fields. Keep it
    // scoped to the newest persisted assistant row, and only when that assistant
    // is the latest persisted message. Otherwise, a background running turn whose
    // active payload happens to repeat an older answer after a newer user prompt
    // can reopen that old row, marking it streaming and applying latest-assistant
    // reveal/glow effects to the wrong message.
    if (!inspectedLatestAssistant &&
        !sawNewerMessage &&
        active.text.trim().isNotEmpty &&
        message.text.trim() == active.text.trim() &&
        message.reasoningText.trim() == active.reasoningText.trim()) {
      return message;
    }
    inspectedLatestAssistant = true;
    sawNewerMessage = true;
  }
  return null;
}

void _adoptPersistedAssistantIdentityForActiveTurn({
  required ChatMessage active,
  required ChatMessage persisted,
}) {
  if (active.id.trim().isEmpty && persisted.id.trim().isNotEmpty) {
    active.id = persisted.id;
  }
  // Active turn seq can be an event seq. Prefer the persisted row's message seq
  // whenever the active projection was matched by text/tool overlap rather than
  // by a stable id.
  if (persisted.seq > 0 && active.seq != persisted.seq) {
    active.seq = persisted.seq;
  }
}

void _normalizeUnmatchedActiveTurnSeqForDisplay(
  List<ChatMessage> messages,
  ChatMessage active,
) {
  if (active.id.trim().isNotEmpty || active.seq == 0) {
    return;
  }
  final activeIndex = messages.indexWhere(
    (message) =>
        message.role == MessageRole.assistant && message.seq == active.seq,
  );
  if (activeIndex < 0 || activeIndex + 1 >= messages.length) {
    return;
  }
  // An unmatched id-less activeTurn seq that collides with an older assistant
  // row is an event seq, not a message seq. Clear it so insertion falls back to
  // the active turn timestamp, keeping the currently streaming answer after the
  // latest user prompt instead of above it.
  if (messages.skip(activeIndex + 1).any(
        (message) => message.role == MessageRole.user,
      )) {
    active.seq = 0;
  }
}

bool _statusOnlyActiveTurnWouldReopenSubstantiveAssistant({
  required ChatMessage active,
  required ChatMessage persisted,
}) {
  return !active.turnDone &&
      active.id.trim().isEmpty &&
      active.text.trim().isEmpty &&
      active.reasoningText.trim().isEmpty &&
      active.tools.isEmpty &&
      active.asks.isEmpty &&
      active.activity.trim().isNotEmpty &&
      _chatAssistantHasSubstantiveDisplayContent(persisted);
}

bool _activeTurnProjectionMatchesLatestPersistedAssistant({
  required ChatMessage active,
  required ChatMessage persisted,
}) {
  if (active.role != MessageRole.assistant ||
      persisted.role != MessageRole.assistant) {
    return false;
  }
  final activeText = active.text.trim();
  final persistedText = persisted.text.trim();
  final activeReasoning = active.reasoningText.trim();
  final persistedReasoning = persisted.reasoningText.trim();
  final textMatches = activeText.isNotEmpty &&
      persistedText.isNotEmpty &&
      (activeText == persistedText ||
          activeText.startsWith(persistedText) ||
          persistedText.startsWith(activeText));
  final reasoningMatches = activeReasoning.isNotEmpty &&
      persistedReasoning.isNotEmpty &&
      (activeReasoning == persistedReasoning ||
          activeReasoning.startsWith(persistedReasoning) ||
          persistedReasoning.startsWith(activeReasoning));
  final toolMatches = active.tools.isNotEmpty &&
      persisted.tools.isNotEmpty &&
      active.tools.keys
          .toSet()
          .intersection(persisted.tools.keys.toSet())
          .isNotEmpty;
  final toolInputMatches = active.tools.isNotEmpty &&
      persisted.tools.isNotEmpty &&
      active.tools.values.toList().any(
            (activeTool) => persisted.tools.values.toList().any(
                  (persistedTool) =>
                      activeTool.name.trim().isNotEmpty &&
                      activeTool.name == persistedTool.name &&
                      _toolInputsRepresentSameCall(
                          activeTool.input, persistedTool.input),
                ),
          );
  final runningActiveOverlapsSubstantiveLatest = !active.turnDone &&
      _chatAssistantHasSubstantiveDisplayContent(active) &&
      _chatAssistantHasSubstantiveDisplayContent(persisted) &&
      (textMatches || reasoningMatches || toolMatches || toolInputMatches);
  final statusOnlyRunningPlaceholderMatches = !active.turnDone &&
      !_chatAssistantHasSubstantiveDisplayContent(active) &&
      !_chatAssistantHasSubstantiveDisplayContent(persisted) &&
      (active.activity.trim().isNotEmpty || persisted.activity.trim().isEmpty);
  final statusOnlyActiveMatchesLatestAssistant = !active.turnDone &&
      !_chatAssistantHasSubstantiveDisplayContent(active) &&
      active.activity.trim().isNotEmpty &&
      (persisted.activity.trim().isNotEmpty ||
          persisted.text.trim().isNotEmpty ||
          persisted.reasoningText.trim().isNotEmpty ||
          persisted.tools.isNotEmpty ||
          persisted.asks.isNotEmpty);
  return textMatches ||
      reasoningMatches ||
      toolMatches ||
      runningActiveOverlapsSubstantiveLatest ||
      statusOnlyRunningPlaceholderMatches ||
      statusOnlyActiveMatchesLatestAssistant;
}

bool _toolInputsRepresentSameCall(String a, String b) {
  final normalizedA = _normalizedToolInput(a);
  final normalizedB = _normalizedToolInput(b);
  return normalizedA.isNotEmpty && normalizedA == normalizedB;
}

String _normalizedToolInput(String input) {
  final trimmed = input.trim();
  if (trimmed.isEmpty) {
    return '';
  }
  try {
    return jsonEncode(_canonicalJsonValue(jsonDecode(trimmed)));
  } catch (_) {
    return trimmed.replaceAll(RegExp(r'\s+'), ' ');
  }
}

dynamic _canonicalJsonValue(dynamic value) {
  if (value is Map) {
    final entries = value.entries
        .map((entry) => MapEntry(entry.key.toString(), entry.value))
        .toList()
      ..sort((a, b) => a.key.compareTo(b.key));
    return <String, dynamic>{
      for (final entry in entries) entry.key: _canonicalJsonValue(entry.value),
    };
  }
  if (value is List) {
    return value.map(_canonicalJsonValue).toList();
  }
  return value;
}

bool _mergeClosedActiveTurnIntoPersistedAssistant({
  required ChatMessage active,
  required ChatMessage persisted,
}) {
  if (!active.turnDone) {
    return false;
  }
  var changed = false;
  final activeText = active.text.trim();
  if (activeText.isNotEmpty && activeText != persisted.text.trim()) {
    // A closed display-state activeTurn is the backend's canonical final
    // assistant response for the just-finished turn. Persisted message windows
    // can lag behind and contain only the streamed work/tool transcript; keep
    // that transcript in elements, but update message.text so the final answer
    // does not disappear when the turn completes while the chat is backgrounded.
    persisted.text = active.text;
    changed = true;
  }
  final activeReasoning = active.reasoningText.trim();
  if (activeReasoning.isNotEmpty &&
      persisted.reasoningText.trim().isEmpty &&
      !persisted.elements.any((element) =>
          element.kind == ConversationElementKind.reasoning &&
          element.text.trim() == activeReasoning)) {
    persisted.appendReasoning(active.reasoningText);
    changed = true;
  }
  for (final tool in active.tools.values.toList()) {
    final existing = persisted.tools[tool.key];
    if (existing == null || existing != tool) {
      persisted.upsertTool(tool);
      changed = true;
    }
  }
  for (final ask in active.asks) {
    final alreadyPresent = persisted.asks.any((existing) =>
        existing.id.trim().isNotEmpty && existing.id == ask.id ||
        existing.question.trim().isNotEmpty &&
            existing.question == ask.question);
    if (!alreadyPresent) {
      persisted.appendAsk(ask);
      changed = true;
    }
  }
  if (active.finishReason.trim().isNotEmpty) {
    persisted.setFinishReason(active.finishReason);
    changed = true;
  }
  persisted.markTurnDone();
  persisted.workforce ??= active.workforce;
  persisted.ttftMs = active.ttftMs == 0 ? persisted.ttftMs : active.ttftMs;
  persisted.tokensPerSecond = active.tokensPerSecond == 0
      ? persisted.tokensPerSecond
      : active.tokensPerSecond;
  return changed;
}

bool _mergeActiveTurnIntoPersistedAssistant({
  required ChatMessage active,
  required ChatMessage persisted,
}) {
  if (active.turnDone) {
    return false;
  }
  final statusOnlyRunningPlaceholderMatches =
      !_chatAssistantHasSubstantiveDisplayContent(active) &&
          !_chatAssistantHasSubstantiveDisplayContent(persisted);
  final statusOnlyActiveMatchesSubstantivePersisted =
      !_chatAssistantHasSubstantiveDisplayContent(active) &&
          active.activity.trim().isNotEmpty &&
          _chatAssistantHasSubstantiveDisplayContent(persisted);
  if (statusOnlyRunningPlaceholderMatches ||
      statusOnlyActiveMatchesSubstantivePersisted) {
    // A background-running chat can be hydrated with a persisted assistant row
    // and then refreshed with a display-state activeTurn whose only visible
    // output is its activity/status. Reuse the persisted row instead of
    // inserting a second assistant message; otherwise the conversation renders
    // duplicate elapsed "Working for ..." blocks for the same turn.
    persisted.turnDone = false;
    persisted.completedAt = null;
    if (active.activity.trim().isNotEmpty &&
        !_shouldSuppressDisplayStateActivityStatus(active.activity)) {
      persisted.setActivity(active.activity);
    }
    persisted.workforce ??= active.workforce;
    return true;
  }
  // Loaded persisted rows default to turnDone even when they are the persisted
  // projection of the still-running active turn. Reopen the matched row so the
  // UI keeps the active spinner/state without throwing away its ordered
  // streamed elements.
  // If the persisted row already has ordered stream elements (text/tool/text),
  // do not replace it with the active-turn projection. Active display-state
  // payloads summarize text/reasoning/tools as separate buckets and cannot
  // reconstruct the original interleaving, which made background-running chats
  // reopen with assistant text and tool calls in a different order. Instead,
  // enrich the persisted row with any newer active payload while preserving the
  // persisted element chronology.
  if (persisted.elements.isEmpty) {
    return false;
  }

  persisted.turnDone = false;
  persisted.completedAt = null;
  var changed = false;
  final activeReasoning = active.reasoningText.trim();
  if (activeReasoning.isNotEmpty &&
      persisted.reasoningText.trim().isEmpty &&
      !persisted.elements.any((element) =>
          element.kind == ConversationElementKind.reasoning &&
          element.text.trim() == activeReasoning)) {
    persisted.appendReasoning(active.reasoningText);
    changed = true;
  }

  final activeText = active.text.trim();
  final persistedText = persisted.text.trim();
  if (activeText.isNotEmpty && activeText != persistedText) {
    final activeTextAlreadyRenderedByPersistedElements =
        _loadedAssistantElementsTextEquals(activeText, persisted.elements);
    if (activeTextAlreadyRenderedByPersistedElements) {
      // Display-state activeTurn can carry an aggregate transcript after a web
      // refresh while the persisted assistant row already has the ordered
      // element transcript (working/status text, tool blocks, assistant text).
      // Appending/replacing with that aggregate makes the refreshed
      // conversation display the same work transcript twice. Preserve the
      // persisted element chronology and treat the active text as already
      // visible.
    } else if (persistedText.isEmpty) {
      if (!persisted.elements.any((element) =>
          element.kind == ConversationElementKind.text &&
          element.text.trim() == activeText)) {
        persisted.appendText(active.text);
      }
      changed = true;
    } else if (activeText.length > persistedText.length &&
        activeText.startsWith(persistedText)) {
      final suffix = active.text.substring(persistedText.length);
      persisted.appendText(suffix);
      changed = true;
    }
  }

  for (final tool in active.tools.values.toList()) {
    final equivalentExisting =
        persisted.tools.values.toList().where((existingTool) {
      return existingTool.name.trim().toLowerCase() ==
              tool.name.trim().toLowerCase() &&
          _normalizedToolInput(existingTool.input) ==
              _normalizedToolInput(tool.input);
    }).firstOrNull;
    if (equivalentExisting != null && equivalentExisting.key != tool.key) {
      final merged = tool.copyWith(id: equivalentExisting.id);
      persisted.upsertTool(merged);
      changed = true;
      continue;
    }
    final existing = persisted.tools[tool.key];
    if (existing != null &&
        existing.id.trim().isNotEmpty &&
        existing.id.trim() == tool.id.trim() &&
        !existing.running &&
        !tool.running) {
      final merged = mergeRuntimeTool(existing, tool);
      persisted.tools[tool.key] = merged;
      for (var i = 0; i < persisted.elements.length; i += 1) {
        final element = persisted.elements[i];
        if (element.kind == ConversationElementKind.tool &&
            (element.toolKey == tool.key || element.tool?.id == tool.id)) {
          persisted.elements[i] = ConversationElement.tool(
            merged,
            startedAt: element.startedAt,
          )..completedAt = element.completedAt;
        }
      }
      changed = changed || existing != merged;
      continue;
    }
    final before = persisted.tools.length;
    if (existing == null || existing != tool) {
      persisted.upsertTool(tool);
      changed = changed || persisted.tools.length != before || existing != tool;
    }
  }
  for (final ask in active.asks) {
    final alreadyPresent = persisted.asks.any((existing) =>
        existing.id.trim().isNotEmpty && existing.id == ask.id ||
        existing.question.trim().isNotEmpty &&
            existing.question == ask.question);
    if (!alreadyPresent) {
      persisted.appendAsk(ask);
      changed = true;
    }
  }
  if (active.activity.trim().isNotEmpty &&
      !_shouldSuppressDisplayStateActivityStatus(active.activity)) {
    persisted.setActivity(active.activity);
    changed = true;
  }
  if (active.finishReason.trim().isNotEmpty) {
    persisted.setFinishReason(active.finishReason);
    changed = true;
  }
  persisted.ttftMs = active.ttftMs == 0 ? persisted.ttftMs : active.ttftMs;
  persisted.tokensPerSecond = active.tokensPerSecond == 0
      ? persisted.tokensPerSecond
      : active.tokensPerSecond;
  return changed || persisted.elements.isNotEmpty;
}

bool _activeTurnShouldReplacePersistedAssistant({
  required ChatMessage active,
  required ChatMessage persisted,
}) {
  // Running display-state responses can include both a persisted assistant row
  // and a fresher active-turn projection for the same seq/id. When reopening a
  // chat that kept running in the background, using the persisted row makes the
  // conversation look older than it did while actively streaming. Prefer the
  // active turn whenever it carries strictly richer visible state.
  if (active.turnDone) {
    return false;
  }
  final activeText = active.text.trim();
  final persistedText = persisted.text.trim();
  if (activeText.isNotEmpty && activeText != persistedText) {
    return persistedText.isEmpty || activeText.length >= persistedText.length;
  }
  final activeReasoning = active.reasoningText.trim();
  final persistedReasoning = persisted.reasoningText.trim();
  if (activeReasoning.isNotEmpty && activeReasoning != persistedReasoning) {
    return persistedReasoning.isEmpty ||
        activeReasoning.length >= persistedReasoning.length;
  }
  if (active.tools.length > persisted.tools.length) {
    return true;
  }
  if (active.asks.length > persisted.asks.length) {
    return true;
  }
  if (active.displayElements.length > persisted.displayElements.length &&
      persisted.displayElements.isEmpty) {
    return true;
  }
  return false;
}

bool _shouldSuppressDisplayStateActivityStatus(String status) {
  final normalized = status.trim().replaceAll(RegExp(r'\s+'), ' ');
  if (normalized.isEmpty) {
    return false;
  }
  return RegExp(r'^worked\b', caseSensitive: false).hasMatch(normalized);
}

class PagedActivityPaging {
  const PagedActivityPaging({
    required this.hasOlderActivity,
    required this.olderActivityCursor,
    required this.activityPageSize,
  });

  factory PagedActivityPaging.fromJson(Map<String, dynamic> json) =>
      PagedActivityPaging(
        hasOlderActivity:
            _bool(json['hasOlderActivity'] ?? json['has_older_activity']),
        olderActivityCursor: _string(
            json['olderActivityCursor'] ?? json['older_activity_cursor']),
        activityPageSize: _int(
          json['activityPageSize'] ?? json['activity_page_size'],
          fallback: 8,
        ),
      );

  final bool hasOlderActivity;
  final String olderActivityCursor;
  final int activityPageSize;
}

class PagedActivityPage {
  const PagedActivityPage({
    required this.items,
    required this.hasOlderActivity,
    required this.olderActivityCursor,
    required this.activityPageSize,
    this.error = '',
  });

  factory PagedActivityPage.fromJson(Map<String, dynamic> json) =>
      PagedActivityPage(
        items: _list(json['items'])
            .map((item) => ProjectChatMessage.fromJson(_jsonMap(item)))
            .where((message) => message.hasDisplayContent)
            .toList(),
        hasOlderActivity:
            _bool(json['hasOlderActivity'] ?? json['has_older_activity']),
        olderActivityCursor: _string(
            json['olderActivityCursor'] ?? json['older_activity_cursor']),
        activityPageSize: _int(
          json['activityPageSize'] ?? json['activity_page_size'],
          fallback: 8,
        ),
        error: _string(json['error']),
      );

  final List<ProjectChatMessage> items;
  final bool hasOlderActivity;
  final String olderActivityCursor;
  final int activityPageSize;
  final String error;
}

class ChatDisplayTurnState {
  ChatDisplayTurnState({
    this.turnId = 0,
    this.id = '',
    this.startedAt,
    this.closed = false,
    this.seq = 0,
    this.text = '',
    this.textPreview = '',
    this.reasoning = '',
    this.reasoningPreview = '',
    this.status = 'running',
    this.finishReason = '',
    this.error = '',
    List<RuntimeTool> tools = const [],
    List<RuntimeAsk> asks = const [],
    this.context,
    this.provider,
    this.tokenSpeed,
    this.workforce,
    this.outputTruncated = false,
    List<ProjectChatMessage> activity = const [],
    this.activityPaging,
  })  : tools = List<RuntimeTool>.unmodifiable(tools),
        asks = List<RuntimeAsk>.unmodifiable(asks),
        activity = List<ProjectChatMessage>.unmodifiable(activity);

  factory ChatDisplayTurnState.fromJson(Map<String, dynamic> json) {
    final contextJson = _jsonMap(json['context']);
    final providerJson = _jsonMap(json['provider']);
    final tokenSpeedJson = _jsonMap(json['tokenSpeed'] ?? json['token_speed']);
    final activityPagingJson =
        _jsonMap(json['activityPaging'] ?? json['activity_paging']);
    return ChatDisplayTurnState(
      turnId: _int(json['turnId'] ?? json['turn_id']),
      id: _string(json['id'] ?? json['messageId'] ?? json['message_id']),
      startedAt: _jsonCreatedAt(json),
      closed: _bool(json['closed']),
      seq: _int(json['seq']),
      text: _string(json['text']),
      textPreview: _string(json['textPreview'] ?? json['text_preview']),
      reasoning: _string(json['reasoning']),
      reasoningPreview:
          _string(json['reasoningPreview'] ?? json['reasoning_preview']),
      status: _string(json['status'], fallback: 'running'),
      finishReason: _string(json['finishReason'] ?? json['finish_reason']),
      error: _string(json['error']),
      tools: _list(json['tools'])
          .map((item) => RuntimeTool.fromJson(_jsonMap(item)))
          .toList(),
      asks: _list(json['asks'])
          .map((item) => RuntimeAsk.fromJson(_jsonMap(item)))
          .toList(),
      context:
          contextJson.isEmpty ? null : RuntimeContext.fromJson(contextJson),
      provider:
          providerJson.isEmpty ? null : RuntimeProvider.fromJson(providerJson),
      tokenSpeed: tokenSpeedJson.isEmpty
          ? null
          : RuntimeTokenSpeed.fromJson(tokenSpeedJson),
      workforce: json['workforce'] == null
          ? null
          : RuntimeWorkforce.fromJson(_jsonMap(json['workforce'])),
      outputTruncated:
          _bool(json['outputTruncated'] ?? json['output_truncated']),
      activity: _list(json['activity'])
          .map((item) => ProjectChatMessage.fromJson(_jsonMap(item)))
          .where((message) => message.hasDisplayContent)
          .toList(),
      activityPaging: activityPagingJson.isEmpty
          ? null
          : PagedActivityPaging.fromJson(activityPagingJson),
    );
  }

  final int turnId;
  final String id;
  final DateTime? startedAt;
  final bool closed;
  final int seq;
  final String text;
  final String textPreview;
  final String reasoning;
  final String reasoningPreview;
  final String status;
  final String finishReason;
  final String error;
  final List<RuntimeTool> tools;
  final List<RuntimeAsk> asks;
  final RuntimeContext? context;
  final RuntimeProvider? provider;
  final RuntimeTokenSpeed? tokenSpeed;
  final RuntimeWorkforce? workforce;
  final bool outputTruncated;
  final List<ProjectChatMessage> activity;
  final PagedActivityPaging? activityPaging;

  String get displayText =>
      outputTruncated && textPreview.trim().isNotEmpty ? textPreview : text;

  String get displayReasoning =>
      outputTruncated && reasoningPreview.trim().isNotEmpty
          ? reasoningPreview
          : reasoning;

  String get displayActivityStatus {
    final value = status.trim();
    return _shouldSuppressDisplayStateActivityStatus(value) ? '' : value;
  }

  ChatMessage? toChatMessage({
    ConversationDisplayMode fallbackDisplayMode = ConversationDisplayMode.codex,
  }) {
    if (!hasDisplayPayload) {
      return null;
    }
    final message = ChatMessage.assistant(
      '',
      turnDone: closed,
      startedAt: startedAt,
      conversationDisplayMode: fallbackDisplayMode,
      finishReason: finishReason,
      id: id,
      seq: seq,
    );
    final reasoningText = displayReasoning;
    if (reasoningText.trim().isNotEmpty) {
      message.appendReasoning(reasoningText);
    }
    final materializePagedActivityBeforeAggregateText =
        fallbackDisplayMode == ConversationDisplayMode.vllm &&
            activityPaging != null &&
            activity.isNotEmpty;
    if (materializePagedActivityBeforeAggregateText) {
      _materializeDisplayStateActivityIntoChatMessage(
        message,
        activity: activity,
        fallbackDisplayMode: fallbackDisplayMode,
      );
    }
    final visibleText = displayText;
    if (visibleText.trim().isNotEmpty) {
      message.appendText(visibleText);
    }
    for (final tool in tools) {
      message.upsertTool(tool);
    }
    for (final ask in asks) {
      message.appendAsk(ask);
    }
    final activityStatus = displayActivityStatus;
    if (closed) {
      message.markTurnDone();
    } else if (activityStatus.isNotEmpty) {
      message.setActivity(activityStatus);
    }
    if (finishReason.trim().isNotEmpty) {
      message.setFinishReason(finishReason);
    }
    final speed = tokenSpeed;
    if (speed != null) {
      message.ttftMs = speed.timeToFirstTokenMs;
      message.tokensPerSecond = speed.tokensPerSecond;
    }
    message.workforce = workforce;
    _attachPagedActivityToChatMessage(
      message,
      activity: activity,
      paging: activityPaging,
      fallbackDisplayMode: fallbackDisplayMode,
    );
    return message;
  }

  bool get hasDisplayPayload =>
      displayText.trim().isNotEmpty ||
      displayReasoning.trim().isNotEmpty ||
      tools.isNotEmpty ||
      asks.isNotEmpty ||
      workforce != null ||
      activity.isNotEmpty ||
      activityPaging != null ||
      displayActivityStatus.isNotEmpty ||
      error.trim().isNotEmpty;
}

void _attachPagedActivityToChatMessage(
  ChatMessage message, {
  required List<ProjectChatMessage> activity,
  required PagedActivityPaging? paging,
  required ConversationDisplayMode fallbackDisplayMode,
}) {
  if (paging == null) {
    return;
  }
  final itemIds = <String>{};
  final elements = <ConversationElement>[];
  for (final projectMessage in _projectChatMessagesInPagedActivityDisplayOrder(
    activity,
  )) {
    final stableId = _pagedActivityStableId(projectMessage);
    if (stableId.isNotEmpty) {
      itemIds.add(stableId);
    }
    final chatActivity = projectMessage.toChatMessage(
      fallbackDisplayMode: fallbackDisplayMode,
    );
    final displayElements = chatActivity.displayElements;
    if (displayElements.isNotEmpty) {
      elements.addAll(displayElements);
    } else if (chatActivity.text.trim().isNotEmpty) {
      elements.add(ConversationElement.text(chatActivity.text));
    }
  }
  message.setPagedActivity(PagedActivityState(
    items: elements,
    itemIds: itemIds,
    hasOlderActivity: paging.hasOlderActivity,
    olderActivityCursor: paging.olderActivityCursor,
    activityPageSize: paging.activityPageSize,
  ));
}

void _materializeDisplayStateActivityIntoChatMessage(
  ChatMessage message, {
  required List<ProjectChatMessage> activity,
  required ConversationDisplayMode fallbackDisplayMode,
}) {
  for (final projectMessage in _projectChatMessagesInPagedActivityDisplayOrder(
    activity,
  )) {
    final chatActivity = projectMessage.toChatMessage(
      fallbackDisplayMode: fallbackDisplayMode,
    );
    final displayElements = chatActivity.displayElements;
    if (displayElements.isNotEmpty) {
      _appendDisplayStateActivityElements(message, displayElements);
    } else if (chatActivity.text.trim().isNotEmpty) {
      message.appendText(
        chatActivity.text,
        startedAt: projectMessage.createdAt,
      );
    }
    for (final tool in chatActivity.tools.values.toList()) {
      message.upsertTool(tool, receivedAt: projectMessage.createdAt);
    }
    for (final ask in chatActivity.asks) {
      message.appendAsk(ask);
    }
  }
}

void _appendDisplayStateActivityElements(
  ChatMessage message,
  List<ConversationElement> elements,
) {
  for (final element in elements) {
    switch (element.kind) {
      case ConversationElementKind.text:
        message.appendText(element.text, startedAt: element.startedAt);
        break;
      case ConversationElementKind.reasoning:
        if (element.text.trim().isNotEmpty) {
          message.appendReasoning(element.text);
        }
        break;
      case ConversationElementKind.tool:
        final tool = element.tool;
        if (tool != null) {
          message.upsertTool(tool, receivedAt: element.startedAt);
        }
        break;
      case ConversationElementKind.ask:
        final ask = element.ask;
        if (ask != null) {
          message.appendAsk(ask);
        }
        break;
      case ConversationElementKind.steerPrompt:
        break;
    }
  }
}

class ChatDisplayStateMetrics {
  const ChatDisplayStateMetrics({
    required this.messageCount,
    required this.renderedMessages,
    required this.retainedEventCount,
    required this.textChars,
    required this.reasoningChars,
    required this.toolCount,
  });

  factory ChatDisplayStateMetrics.fromJson(Map<String, dynamic> json) {
    return ChatDisplayStateMetrics(
      messageCount: _int(json['messageCount'] ?? json['message_count']),
      renderedMessages:
          _int(json['renderedMessages'] ?? json['rendered_messages']),
      retainedEventCount:
          _int(json['retainedEventCount'] ?? json['retained_event_count']),
      textChars: _int(json['textChars'] ?? json['text_chars']),
      reasoningChars: _int(json['reasoningChars'] ?? json['reasoning_chars']),
      toolCount: _int(json['toolCount'] ?? json['tool_count']),
    );
  }

  static const empty = ChatDisplayStateMetrics(
    messageCount: 0,
    renderedMessages: 0,
    retainedEventCount: 0,
    textChars: 0,
    reasoningChars: 0,
    toolCount: 0,
  );

  final int messageCount;
  final int renderedMessages;
  final int retainedEventCount;
  final int textChars;
  final int reasoningChars;
  final int toolCount;
}

class ChatHistoryMutationResult {
  ChatHistoryMutationResult({required this.archived});

  factory ChatHistoryMutationResult.fromJson(Map<String, dynamic> json) {
    return ChatHistoryMutationResult(
      archived: _int(json['archived'], fallback: _int(json['removed'])),
    );
  }

  final int archived;
}
