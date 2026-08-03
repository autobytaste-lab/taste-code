// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of 'runtime_models.dart';

class ConversationSummary {
  ConversationSummary({
    required String chatId,
    required this.title,
    this.workspacePath = '',
    this.preview = '',
    this.turnCount = 0,
    this.userCount = 0,
    this.assistantCount = 0,
    this.messageCount = 0,
    this.toolCount = 0,
    this.active = false,
    bool running = false,
    this.waiting = false,
    this.status = '',
    this.hasUnread = false,
    this.hasError = false,
    this.modelRoute = ChatModelRoute.empty,
    this.hydrated = false,
    DateTime? createdAt,
    DateTime? updatedAt,
  })  : chatId = canonicalChatHistoryId(chatId),
        running = running && !isTerminalConversationStatus(status),
        createdAt = createdAt ?? updatedAt ?? DateTime.now(),
        updatedAt = updatedAt ?? DateTime.now();

  factory ConversationSummary.fromChat(
    ChatConversation chat, {
    required bool active,
  }) {
    var toolCount = chat.toolFeed.length;
    var hasRunningTool = chat.toolFeed.any((tool) => tool.running);
    final countMessageTools = toolCount == 0;
    var title = chat.title;
    var titleResolved = false;
    var preview = chat.busy ? chat.status : 'No messages yet';
    var userCount = 0;
    var assistantCount = 0;
    for (final message in chat.messages) {
      final rawText = message.text;
      final text = chatMessagePreviewSource(message);
      final hasText = text.trim().isNotEmpty;
      if (message.role == MessageRole.user) {
        userCount += 1;
        if (!titleResolved && rawText.trim().isNotEmpty) {
          title = previewText(rawText, max: 72);
          titleResolved = true;
        }
      } else if (message.role == MessageRole.assistant) {
        assistantCount += 1;
      }
      if (hasText) {
        preview = previewText(text, max: 140);
      }
      if (countMessageTools) {
        toolCount += message.tools.length;
      }
      if (!hasRunningTool) {
        if (message.tools.values.toList().any((tool) => tool.running)) {
          hasRunningTool = true;
        }
      }
    }
    final terminalStatus = isTerminalConversationStatus(chat.status);
    return ConversationSummary(
      chatId: canonicalChatHistoryId(chat.id),
      title: title,
      workspacePath: chat.workspacePath,
      preview: preview,
      turnCount: userCount,
      userCount: userCount,
      assistantCount: assistantCount,
      messageCount: userCount + assistantCount,
      toolCount: toolCount,
      active: active,
      running: !terminalStatus && (chat.hasLiveWork || hasRunningTool),
      waiting: chat.status == 'waiting',
      status: chat.status,
      hasUnread: false,
      hasError: _conversationStatusIsError(chat.status),
      modelRoute: chat.modelRoute,
      hydrated: active,
      createdAt: chat.createdAt,
      updatedAt: chat.updatedAt,
    );
  }

  final String chatId;
  final String title;
  final String workspacePath;
  final String preview;
  final int turnCount;
  final int userCount;
  final int assistantCount;
  final int messageCount;
  final int toolCount;
  final bool active;
  final bool running;
  final bool waiting;
  final String status;
  final bool hasUnread;
  final bool hasError;
  final ChatModelRoute modelRoute;
  final bool hydrated;
  final DateTime createdAt;
  final DateTime updatedAt;

  ConversationSummary copyWith({
    String? chatId,
    String? title,
    String? workspacePath,
    String? preview,
    int? turnCount,
    int? userCount,
    int? assistantCount,
    int? messageCount,
    int? toolCount,
    bool? active,
    bool? running,
    bool? waiting,
    String? status,
    bool? hasUnread,
    bool? hasError,
    ChatModelRoute? modelRoute,
    bool? hydrated,
    DateTime? createdAt,
    DateTime? updatedAt,
  }) {
    return ConversationSummary(
      chatId: chatId ?? this.chatId,
      title: title ?? this.title,
      workspacePath: workspacePath ?? this.workspacePath,
      preview: preview ?? this.preview,
      turnCount: turnCount ?? this.turnCount,
      userCount: userCount ?? this.userCount,
      assistantCount: assistantCount ?? this.assistantCount,
      messageCount: messageCount ?? this.messageCount,
      toolCount: toolCount ?? this.toolCount,
      active: active ?? this.active,
      running: running ?? this.running,
      waiting: waiting ?? this.waiting,
      status: status ?? this.status,
      hasUnread: hasUnread ?? this.hasUnread,
      hasError: hasError ?? this.hasError,
      modelRoute: modelRoute ?? this.modelRoute,
      hydrated: hydrated ?? this.hydrated,
      createdAt: createdAt ?? this.createdAt,
      updatedAt: updatedAt ?? this.updatedAt,
    );
  }

  ConversationSummary applyBackgroundText(String text) {
    if (text.isEmpty) {
      return this;
    }
    final separator = preview.isEmpty || preview.endsWith(' ') ? '' : ' ';
    final nextPreview = previewText('$preview$separator$text', max: 140);
    // Background/live preview text is a visual state refresh, not a new user
    // turn. Keep the existing activity timestamp so a sidebar row does not jump
    // to the top of chat history every time streaming state changes.
    return copyWith(preview: nextPreview);
  }
}

String conversationSummaryTitleAfterChatUpdate(
  ConversationSummary previous,
  ChatConversation chat,
) {
  final resolved = chat.resolvedTitle.trim();
  final previousTitle = previous.title.trim();
  if (resolved.isEmpty) {
    return previousTitle.isEmpty ? chat.title : previous.title;
  }
  if (conversationSummaryTitleIsPlaceholder(previousTitle)) {
    return resolved;
  }
  return previous.title;
}

bool conversationSummaryTitleIsPlaceholder(String title) {
  switch (title.trim().toLowerCase()) {
    case '':
    case 'new chat':
    case 'chat history':
    case 'no messages yet':
      return true;
    default:
      return false;
  }
}

bool conversationSummaryVisibleFieldsChanged(
  ConversationSummary before,
  ConversationSummary after,
) {
  return before.title != after.title ||
      before.preview != after.preview ||
      before.status != after.status ||
      before.running != after.running ||
      before.waiting != after.waiting ||
      before.active != after.active ||
      before.hydrated != after.hydrated ||
      before.toolCount != after.toolCount ||
      before.hasUnread != after.hasUnread ||
      before.hasError != after.hasError;
}

bool conversationSummaryCompactFieldsChanged(
  ConversationSummary before,
  ConversationSummary after,
) {
  return before.title != after.title ||
      before.status != after.status ||
      before.running != after.running ||
      before.waiting != after.waiting ||
      before.active != after.active ||
      before.hydrated != after.hydrated ||
      before.hasUnread != after.hasUnread ||
      before.hasError != after.hasError;
}

bool _conversationStatusIsError(String status) {
  final normalized = status.trim().toLowerCase();
  return normalized == 'error' ||
      normalized == 'failed' ||
      normalized == 'failure' ||
      normalized.contains('error') ||
      normalized.contains('failed');
}

bool refreshedConversationWouldDowngradeHydratedDetail(
  ConversationDetail existingDetail, {
  required ChatConversation refreshed,
  required bool refreshedTruncated,
  required int refreshedOmittedMessages,
  required bool backendRunning,
}) {
  final existing = existingDetail.chat;
  if (existing.messages.isEmpty || refreshed.messages.isEmpty) {
    return false;
  }
  final refreshIsPartial = refreshedTruncated || refreshedOmittedMessages > 0;
  if (existingDetail.isFullyLoaded &&
      refreshIsPartial &&
      existing.messages.length >= refreshed.messages.length) {
    return true;
  }
  if (existing.hasLiveWork || backendRunning) {
    return false;
  }
  if (refreshIsPartial) {
    return existing.messages.length >= refreshed.messages.length;
  }
  if (existing.messages.length > refreshed.messages.length) {
    return true;
  }
  final existingTextChars = conversationDisplayTextChars(existing);
  final refreshedTextChars = conversationDisplayTextChars(refreshed);
  return existingTextChars > refreshedTextChars + 256;
}

int conversationDisplayTextChars(ChatConversation chat) {
  return chat.messages.fold<int>(0, (total, message) {
    return total +
        message.text.length +
        message.reasoningText.length +
        message.displayElements.fold<int>(
          0,
          (elementTotal, element) => elementTotal + element.text.length,
        );
  });
}

class ConversationDetailCachePolicy {
  const ConversationDetailCachePolicy({required this.maxHydratedInactive});

  final int maxHydratedInactive;

  static ConversationDetailCachePolicy forMobile() {
    return const ConversationDetailCachePolicy(maxHydratedInactive: 1);
  }

  static ConversationDetailCachePolicy forDesktop() {
    return const ConversationDetailCachePolicy(maxHydratedInactive: 3);
  }
}

class ConversationDetail {
  ConversationDetail({
    required this.chat,
    String? hydratedThrough,
    this.hydratedThroughSeq = 0,
    this.originalMessageCount = 0,
    this.isFullyLoaded = false,
    DateTime? lastAccessedAt,
  })  : hydratedThrough = hydratedThrough ?? DateTime.now().toIso8601String(),
        lastAccessedAt = lastAccessedAt ?? DateTime.now();

  factory ConversationDetail.fromProjectConversation(
    ProjectChatConversation conversation, {
    String workspacePath = '',
    RuntimeContext? context,
    String? hydratedThrough,
  }) {
    return ConversationDetail(
      chat: conversation.toChatConversation(
        workspacePath: workspacePath,
        context: context,
      ),
      hydratedThrough: hydratedThrough ??
          (conversation.loadedThrough.trim().isEmpty
              ? null
              : conversation.loadedThrough),
      hydratedThroughSeq: conversation.loadedThroughSeq,
      originalMessageCount: conversation.totalMessages,
      isFullyLoaded: !conversation.hasMoreBefore,
    );
  }

  final ChatConversation chat;
  final String hydratedThrough;
  final int hydratedThroughSeq;
  final int originalMessageCount;
  final bool isFullyLoaded;
  final DateTime lastAccessedAt;

  ConversationDetail markAccessed() {
    return ConversationDetail(
      chat: chat,
      hydratedThrough: hydratedThrough,
      hydratedThroughSeq: hydratedThroughSeq,
      originalMessageCount: originalMessageCount,
      isFullyLoaded: isFullyLoaded,
      lastAccessedAt: DateTime.now(),
    );
  }

  ConversationDetail markFullyLoaded() {
    return ConversationDetail(
      chat: chat,
      hydratedThrough: hydratedThrough,
      hydratedThroughSeq: hydratedThroughSeq,
      originalMessageCount: originalMessageCount,
      isFullyLoaded: true,
      lastAccessedAt: lastAccessedAt,
    );
  }
}
