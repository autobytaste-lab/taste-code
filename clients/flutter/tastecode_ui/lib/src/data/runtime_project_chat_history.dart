// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of 'runtime_models.dart';

class ProjectChatHistoryItem {
  ProjectChatHistoryItem({
    required String chatId,
    String? sessionGroupId,
    required this.title,
    required this.preview,
    required this.turnCount,
    required this.userCount,
    required this.assistantCount,
    required this.messageCount,
    required this.active,
    required bool running,
    required this.status,
    this.hasUnread = false,
    this.hasError = false,
    this.modelRoute = ChatModelRoute.empty,
    DateTime? createdAt,
    DateTime? updatedAt,
  })  : chatId = canonicalChatHistoryId(chatId),
        sessionGroupId = canonicalChatHistoryId(
          sessionGroupId?.trim().isNotEmpty == true ? sessionGroupId! : chatId,
        ),
        running = running && !isTerminalConversationStatus(status),
        createdAt = createdAt ?? updatedAt ?? DateTime.now(),
        updatedAt = updatedAt ?? createdAt ?? DateTime.now();

  factory ProjectChatHistoryItem.fromJson(Map<String, dynamic> json) {
    final chatId = canonicalChatHistoryId(_string(json['chatId']));
    final sessionGroupId = canonicalChatHistoryId(
      _string(
        json['sessionGroupId'] ??
            json['session_group_id'] ??
            json['groupId'] ??
            json['group_id'],
        fallback: chatId,
      ),
    );
    final rawTitle = _string(json['title']);
    final preview = _string(json['preview']);
    final status = _string(json['status']);
    return ProjectChatHistoryItem(
      chatId: chatId,
      sessionGroupId: sessionGroupId,
      title: chatHistoryDisplayTitle(
        _isIdentifierHistoryTitle(rawTitle, chatId) ? '' : rawTitle,
        fallback: preview,
      ),
      preview: preview,
      turnCount: _int(json['turnCount']),
      userCount: _int(json['userCount'], fallback: _int(json['turnCount'])),
      assistantCount: _int(json['assistantCount']),
      messageCount: _int(json['messageCount']),
      active: _bool(json['active']),
      running: _bool(json['running']) && !isTerminalConversationStatus(status),
      status: status,
      hasUnread: _bool(json['hasUnread'] ?? json['has_unread']),
      hasError: _bool(json['hasError'] ?? json['has_error']),
      modelRoute: ChatModelRoute.fromJson(json),
      createdAt: _dateTime(
        json['createdAt'] ?? json['created'] ?? json['updated'],
        fallback: DateTime.fromMillisecondsSinceEpoch(0),
      ),
      updatedAt: _dateTime(
        json['updatedAt'] ??
            json['updated'] ??
            json['createdAt'] ??
            json['created'],
        fallback: DateTime.fromMillisecondsSinceEpoch(0),
      ),
    );
  }

  factory ProjectChatHistoryItem.fromChat(
    ChatConversation chat, {
    required bool active,
  }) {
    final rawTitle = chat.resolvedTitle;
    return ProjectChatHistoryItem(
      chatId: canonicalChatHistoryId(chat.id),
      sessionGroupId: canonicalChatHistoryId(chat.id),
      title: chatHistoryDisplayTitle(
        _isIdentifierHistoryTitle(rawTitle, chat.id) ? '' : rawTitle,
        fallback: chat.preview,
      ),
      preview: chat.preview,
      turnCount: chat.userCount,
      userCount: chat.userCount,
      assistantCount: chat.assistantCount,
      messageCount: chat.messageCount,
      active: active,
      running: chat.hasLiveWork && !isTerminalConversationStatus(chat.status),
      status: chat.status,
      hasUnread: false,
      hasError: chat.status.trim().toLowerCase().contains('error') ||
          chat.status.trim().toLowerCase().contains('failed'),
      modelRoute: chat.modelRoute,
      createdAt: chat.createdAt,
      updatedAt: chat.updatedAt,
    );
  }

  factory ProjectChatHistoryItem.fromSummary(ConversationSummary summary) {
    final rawTitle =
        summary.title.trim().isEmpty ? 'Chat history' : summary.title;
    return ProjectChatHistoryItem(
      chatId: canonicalChatHistoryId(summary.chatId),
      sessionGroupId: canonicalChatHistoryId(summary.chatId),
      title: chatHistoryDisplayTitle(
        _isIdentifierHistoryTitle(rawTitle, summary.chatId) ? '' : rawTitle,
        fallback: summary.preview,
      ),
      preview: summary.preview,
      turnCount: summary.turnCount,
      userCount: summary.userCount,
      assistantCount: summary.assistantCount,
      messageCount: summary.messageCount,
      active: summary.active,
      running: summary.running && !isTerminalConversationStatus(summary.status),
      status: summary.status,
      hasUnread: summary.hasUnread,
      hasError: summary.hasError,
      modelRoute: summary.modelRoute,
      createdAt: summary.createdAt,
      updatedAt: summary.updatedAt,
    );
  }

  final String chatId;
  final String sessionGroupId;
  final String title;
  final String preview;
  final int turnCount;
  final int userCount;
  final int assistantCount;
  final int messageCount;
  final bool active;
  final bool running;
  final String status;
  final bool hasUnread;
  final bool hasError;
  final ChatModelRoute modelRoute;
  final DateTime createdAt;
  final DateTime updatedAt;

  String get promptSummary {
    final summary = title.trim().isNotEmpty ? title.trim() : preview.trim();
    return summary.isEmpty ? 'Chat history' : summary;
  }

  ProjectChatHistoryItem copyWith({
    String? chatId,
    String? sessionGroupId,
    String? title,
    String? preview,
    int? turnCount,
    int? userCount,
    int? assistantCount,
    int? messageCount,
    bool? active,
    bool? running,
    String? status,
    bool? hasUnread,
    bool? hasError,
    ChatModelRoute? modelRoute,
    DateTime? createdAt,
    DateTime? updatedAt,
  }) {
    return ProjectChatHistoryItem(
      chatId: chatId ?? this.chatId,
      sessionGroupId: sessionGroupId ?? this.sessionGroupId,
      title: title ?? this.title,
      preview: preview ?? this.preview,
      turnCount: turnCount ?? this.turnCount,
      userCount: userCount ?? this.userCount,
      assistantCount: assistantCount ?? this.assistantCount,
      messageCount: messageCount ?? this.messageCount,
      active: active ?? this.active,
      running: running ?? this.running,
      status: status ?? this.status,
      hasUnread: hasUnread ?? this.hasUnread,
      hasError: hasError ?? this.hasError,
      modelRoute: modelRoute ?? this.modelRoute,
      createdAt: createdAt ?? this.createdAt,
      updatedAt: updatedAt ?? this.updatedAt,
    );
  }
}
