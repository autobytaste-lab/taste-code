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
    final active = running
        ? activeTurn?.toChatMessage(
            fallbackDisplayMode: _conversationDisplayModeForRoute(modelRoute),
          )
        : null;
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
        conversation.activeAssistant = persistedActive;
      } else {
        conversation.activeAssistant = active;
        insertChatMessageInDisplayOrder(conversation.messages, active);
      }
    }
    return conversation;
  }
}

ChatMessage? _matchingPersistedActiveAssistant(
  List<ChatMessage> messages,
  ChatMessage active,
) {
  for (final message in messages.reversed) {
    if (message.role != MessageRole.assistant) {
      continue;
    }
    if (active.seq > 0 && message.seq == active.seq) {
      return message;
    }
    if (active.id.trim().isNotEmpty && message.id == active.id) {
      return message;
    }
    if (active.text.trim().isNotEmpty &&
        message.text.trim() == active.text.trim() &&
        message.reasoningText.trim() == active.reasoningText.trim()) {
      return message;
    }
  }
  return null;
}

class ChatDisplayTurnState {
  ChatDisplayTurnState({
    this.turnId = 0,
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
    this.outputTruncated = false,
  })  : tools = List<RuntimeTool>.unmodifiable(tools),
        asks = List<RuntimeAsk>.unmodifiable(asks);

  factory ChatDisplayTurnState.fromJson(Map<String, dynamic> json) {
    final contextJson = _jsonMap(json['context']);
    final providerJson = _jsonMap(json['provider']);
    final tokenSpeedJson = _jsonMap(json['tokenSpeed'] ?? json['token_speed']);
    return ChatDisplayTurnState(
      turnId: _int(json['turnId'] ?? json['turn_id']),
      startedAt:
          DateTime.tryParse(_string(json['startedAt'] ?? json['started_at'])),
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
      outputTruncated:
          _bool(json['outputTruncated'] ?? json['output_truncated']),
    );
  }

  final int turnId;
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
  final bool outputTruncated;

  String get displayText =>
      outputTruncated && textPreview.trim().isNotEmpty ? textPreview : text;

  String get displayReasoning =>
      outputTruncated && reasoningPreview.trim().isNotEmpty
          ? reasoningPreview
          : reasoning;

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
      seq: seq,
    );
    final reasoningText = displayReasoning;
    if (reasoningText.trim().isNotEmpty) {
      message.appendReasoning(reasoningText);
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
    if (closed) {
      message.markTurnDone();
    } else {
      message.setActivity(status);
    }
    if (finishReason.trim().isNotEmpty) {
      message.setFinishReason(finishReason);
    }
    final speed = tokenSpeed;
    if (speed != null) {
      message.ttftMs = speed.timeToFirstTokenMs;
      message.tokensPerSecond = speed.tokensPerSecond;
    }
    return message;
  }

  bool get hasDisplayPayload =>
      displayText.trim().isNotEmpty ||
      displayReasoning.trim().isNotEmpty ||
      tools.isNotEmpty ||
      asks.isNotEmpty ||
      status.trim().isNotEmpty ||
      error.trim().isNotEmpty;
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
