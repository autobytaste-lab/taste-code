part of 'runtime_models.dart';

class ChatConversation {
  ChatConversation({
    required this.id,
    required this.title,
    this.workspacePath = '',
    this.context,
    this.modelRoute = ChatModelRoute.empty,
    this.status = 'ready',
    List<ActiveSkillRef> activeSkills = const [],
    DateTime? createdAt,
    this.hasMoreBefore = false,
    this.totalBackendMessages = 0,
  })  : activeSkills = List<ActiveSkillRef>.from(activeSkills),
        createdAt = createdAt ?? DateTime.now();

  final String id;
  final String title;
  final String workspacePath;
  final DateTime createdAt;
  final messages = <ChatMessage>[];
  final toolFeed = <RuntimeTool>[];
  List<ActiveSkillRef> activeSkills;
  List<QueuedChatInput> queuedInputs = const [];
  StreamSubscription<RuntimeEvent>? activeTurnSubscription;
  Completer<void>? activeTurnDone;
  ChatMessage? activeAssistant;
  RuntimeContext? context;
  ChatModelRoute modelRoute;
  bool busy = false;
  bool stopRequested = false;
  bool inactiveStreamTextCompacted = false;
  bool AutoByTasteBootstrapped = false;
  bool contextOverLimitNoticeShown = false;
  String activeInput = '';
  String status;
  final compactionNoticeKeys = <String>{};

  /// Whether there are more messages before the current window (truncated view).
  bool hasMoreBefore;

  /// Total message count from the backend, or 0 if unknown.
  int totalBackendMessages;

  int get userCount =>
      messages.where((message) => message.role == MessageRole.user).length;

  int get assistantCount =>
      messages.where((message) => message.role == MessageRole.assistant).length;

  int get messageCount => userCount + assistantCount;

  String get resolvedTitle {
    for (final message in messages) {
      if (message.role == MessageRole.user && message.text.trim().isNotEmpty) {
        return previewText(message.text, max: 72);
      }
    }
    return title;
  }

  String get preview {
    for (final message in messages.reversed) {
      final text = chatMessagePreviewSource(message);
      if (text.trim().isNotEmpty) {
        return previewText(text, max: 140);
      }
    }
    if (busy) {
      return status;
    }
    return 'No messages yet';
  }

  DateTime get updatedAt {
    for (final message in messages.reversed) {
      final completedAt = message.completedAt;
      if (completedAt != null) {
        return completedAt;
      }
      return message.startedAt;
    }
    return createdAt;
  }

  bool get hasLiveWork {
    if (busy || queuedInputs.isNotEmpty) {
      return true;
    }
    if (activeTurnSubscription != null ||
        activeTurnDone?.isCompleted == false ||
        activeAssistant?.turnDone == false) {
      return true;
    }
    final workforce = activeAssistant?.workforce;
    return workforce != null && workforce.hasActiveAgents;
  }

  bool get canStop => busy && activeTurnSubscription != null;

  bool get isReusableEmptyChat {
    return activeSkills.isEmpty &&
        messages.isEmpty &&
        toolFeed.isEmpty &&
        queuedInputs.isEmpty &&
        activeAssistant == null &&
        !AutoByTasteBootstrapped &&
        !busy;
  }
}

void insertChatMessageInDisplayOrder(
  List<ChatMessage> messages,
  ChatMessage message,
) {
  var insertAt = messages.length;
  for (var index = messages.length - 1; index >= 0; index--) {
    final existing = messages[index];
    if (!existing.startedAt.isAfter(message.startedAt)) {
      break;
    }
    insertAt = index;
  }
  messages.insert(insertAt, message);
}

void preserveLiveRuntimeStateForRefreshedChat(
  ChatConversation source,
  ChatConversation target, {
  bool backendRunning = true,
}) {
  if (!backendRunning) {
    target
      ..busy = false
      ..status = 'ready'
      ..activeTurnSubscription = null
      ..activeTurnDone = null
      ..activeAssistant = null
      ..activeInput = ''
      ..stopRequested = false;
    _markIncompleteAssistantMessagesDone(target);
    for (var i = 0; i < target.toolFeed.length; i += 1) {
      final tool = target.toolFeed[i];
      if (tool.running) {
        target.toolFeed[i] = tool.copyWith(running: false);
      }
    }
    return;
  }
  if (!source.hasLiveWork) {
    return;
  }
  target
    ..activeSkills = source.activeSkills
    ..busy = source.busy
    ..stopRequested = source.stopRequested
    ..activeInput = source.activeInput
    ..status = source.status.trim().isEmpty ? target.status : source.status
    ..queuedInputs = source.queuedInputs
    ..activeTurnSubscription = source.activeTurnSubscription
    ..activeTurnDone = source.activeTurnDone
    ..activeAssistant = source.activeAssistant
    ..inactiveStreamTextCompacted = source.inactiveStreamTextCompacted
    ..AutoByTasteBootstrapped =
        source.AutoByTasteBootstrapped || target.AutoByTasteBootstrapped
    ..contextOverLimitNoticeShown = source.contextOverLimitNoticeShown;
  target.compactionNoticeKeys
    ..clear()
    ..addAll(source.compactionNoticeKeys);
  target.toolFeed
    ..clear()
    ..addAll(source.toolFeed);

  final activeAssistant = source.activeAssistant;
  if (activeAssistant != null) {
    replaceRefreshedActiveAssistantMessage(target, activeAssistant);
  }
}

void _markIncompleteAssistantMessagesDone(ChatConversation chat,
    {DateTime? at}) {
  final completedAt = at ?? DateTime.now();
  for (final message in chat.messages) {
    if (message.role == MessageRole.assistant && !message.turnDone) {
      message.markTurnDone(completedAt);
    }
  }
}

void replaceRefreshedActiveAssistantMessage(
  ChatConversation chat,
  ChatMessage activeAssistant,
) {
  if (chat.messages.any((message) => identical(message, activeAssistant))) {
    return;
  }
  final refreshedActive = chat.activeAssistant;
  if (refreshedActive != null) {
    final refreshedIndex = chat.messages.indexWhere(
      (message) => identical(message, refreshedActive),
    );
    if (refreshedIndex >= 0) {
      chat.messages[refreshedIndex] = activeAssistant;
      return;
    }
  }
  for (var index = chat.messages.length - 1; index >= 0; index--) {
    final message = chat.messages[index];
    if (message.role == MessageRole.assistant && !message.turnDone) {
      chat.messages[index] = activeAssistant;
      return;
    }
  }
  insertChatMessageInDisplayOrder(chat.messages, activeAssistant);
}

String chatMessagePreviewSource(ChatMessage message) {
  if (message.role == MessageRole.user) {
    return message.text;
  }
  final copyText = message.copyText.trim();
  if (copyText.isNotEmpty) {
    return copyText;
  }
  final displayText = message.displayElements
      .where((element) => element.kind == ConversationElementKind.text)
      .map((element) => element.text)
      .join(' ')
      .trim();
  if (displayText.isNotEmpty) {
    return displayText;
  }
  return '';
}

bool shouldRetainInactiveAssistantDetail(
  ChatConversation chat, {
  required bool active,
}) {
  if (active) {
    return true;
  }
  if (chat.busy || chat.activeAssistant != null) {
    return true;
  }
  if (chat.queuedInputs.isNotEmpty) {
    return true;
  }
  if (chat.status.trim().toLowerCase().contains('waiting')) {
    return true;
  }
  if (chat.activeAssistant?.asks.isNotEmpty == true) {
    return true;
  }
  return false;
}

RuntimeTool runtimeToolForInactiveSummary(
  ChatConversation chat,
  RuntimeTool tool, {
  required bool active,
}) {
  return shouldRetainInactiveAssistantDetail(chat, active: active)
      ? tool
      : tool.summaryOnly();
}

String composeSkillPrompt({
  required String userPrompt,
  required List<ActiveSkillRef> skills,
  required Map<String, String> details,
}) {
  if (skills.isEmpty) {
    return userPrompt;
  }
  final buffer = StringBuffer()
    ..writeln('Active skills in stack order:')
    ..writeln();
  for (var index = 0; index < skills.length; index++) {
    final skill = skills[index];
    final markdown = details[skill.id]?.trim() ?? '';
    buffer
      ..writeln('## Skill ${index + 1}: ${skill.name}')
      ..writeln('Source: ${skill.source}')
      ..writeln()
      ..writeln(
        markdown.isEmpty
            ? '(Skill Markdown unavailable; use the skill name and source as context.)'
            : markdown,
      )
      ..writeln();
  }
  buffer
    ..writeln('## User prompt')
    ..write(userPrompt);
  return buffer.toString();
}

ChatConversation? findReusableEmptyChat(Iterable<ChatConversation> chats) {
  for (final chat in chats) {
    if (chat.isReusableEmptyChat) {
      return chat;
    }
  }
  return null;
}

ChatConversation? findReusableEmptyChatForWorkspace(
  Iterable<ChatConversation> chats,
  String workspacePath,
) {
  for (final chat in chats) {
    if (chat.isReusableEmptyChat &&
        sameWorkspacePath(chat.workspacePath, workspacePath)) {
      return chat;
    }
  }
  return null;
}
