// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of 'runtime_models.dart';

const String runningChatConversationCachePrefsKey =
    'tastecode.runningChatConversations.v1';
const int runningChatConversationCacheSchemaVersion = 1;
const int _runningChatCacheMaxMessagesPerConversation = 12;
const int _runningChatCacheMaxTextChars = 48000;
const int _runningChatCacheMaxReasoningChars = 16000;

String _trimCacheText(String text, int maxChars) {
  if (text.length <= maxChars) {
    return text;
  }
  return text.substring(text.length - maxChars);
}

DateTime? _dateTimeFromCacheJson(Object? value) {
  final text = _string(value).trim();
  if (text.isEmpty) {
    return null;
  }
  return DateTime.tryParse(text);
}

String _dateTimeToCacheJson(DateTime? value) =>
    value?.toUtc().toIso8601String() ?? '';

Map<String, dynamic> _chatMessageToRunningCacheJson(ChatMessage message) {
  return <String, dynamic>{
    'role': message.role.name,
    'text': _trimCacheText(message.text, _runningChatCacheMaxTextChars),
    if (message.reasoningText.trim().isNotEmpty)
      'reasoningText': _trimCacheText(
        message.reasoningText,
        _runningChatCacheMaxReasoningChars,
      ),
    'startedAt': _dateTimeToCacheJson(message.startedAt),
    if (message.completedAt != null)
      'completedAt': _dateTimeToCacheJson(message.completedAt),
    'turnDone': message.turnDone,
    if (message.id.trim().isNotEmpty) 'id': message.id.trim(),
    if (message.seq > 0) 'seq': message.seq,
    if (message.finishReason.trim().isNotEmpty)
      'finishReason': message.finishReason.trim(),
    if (message.attachments.isNotEmpty)
      'attachments': message.attachments.map((item) => item.toJson()).toList(),
    if (message.role == MessageRole.assistant) ...<String, dynamic>{
      'conversationDisplayMode': message.conversationDisplayMode.name,
      if (message.renderReasoningTextAsRaw) 'renderReasoningTextAsRaw': true,
      if (message.toolCallParser.trim().isNotEmpty)
        'toolCallParser': message.toolCallParser.trim(),
      if (message.activity.trim().isNotEmpty)
        'activity': message.activity.trim(),
    } else ...<String, dynamic>{
      'thinkingMode': message.thinkingMode.name,
      'hasExplicitThinkingMode': message.hasExplicitThinkingMode,
    },
  };
}

ChatMessage _chatMessageFromRunningCacheJson(Map<String, dynamic> json) {
  final role = _string(json['role']).trim().toLowerCase();
  final startedAt = _dateTimeFromCacheJson(json['startedAt']);
  final completedAt = _dateTimeFromCacheJson(json['completedAt']);
  final text = _string(json['text']);
  final id = _string(json['id']).trim();
  final seq = _int(json['seq']);
  final finishReason = _string(json['finishReason']).trim();
  if (role == MessageRole.user.name) {
    final message = ChatMessage.user(
      text,
      startedAt: startedAt,
      attachments: _list(json['attachments'])
          .map((item) => ChatAttachment.fromJson(_jsonMap(item)))
          .toList(growable: false),
      thinkingMode: chatThinkingModeFromName(_string(json['thinkingMode'])),
      hasExplicitThinkingMode: _bool(json['hasExplicitThinkingMode']),
      finishReason: finishReason,
      id: id,
      seq: seq,
    );
    if (completedAt != null) {
      message.completedAt = completedAt;
    }
    return message;
  }
  final mode = conversationDisplayModeFromName(
    _string(json['conversationDisplayMode']),
  );
  final message = ChatMessage.assistant(
    text,
    turnDone: _bool(json['turnDone']),
    startedAt: startedAt,
    conversationDisplayMode: mode,
    toolCallParser: _string(json['toolCallParser']).trim(),
    renderReasoningTextAsRaw: _bool(json['renderReasoningTextAsRaw']),
    reasoningText: _string(json['reasoningText']),
    finishReason: finishReason,
    id: id,
    seq: seq,
  );
  if (completedAt != null) {
    message.completedAt = completedAt;
  }
  message.activity = _string(json['activity']).trim();
  return message;
}

ConversationDisplayMode conversationDisplayModeFromName(String name) {
  final normalized = name.trim().toLowerCase();
  for (final mode in ConversationDisplayMode.values) {
    if (mode.name.toLowerCase() == normalized) {
      return mode;
    }
  }
  return ConversationDisplayMode.codex;
}

ChatThinkingMode chatThinkingModeFromName(String name) {
  final normalized = name.trim().toLowerCase();
  for (final mode in ChatThinkingMode.values) {
    if (mode.name.toLowerCase() == normalized) {
      return mode;
    }
  }
  return ChatThinkingMode.general;
}

Map<String, dynamic> queuedChatInputToRunningCacheJson(QueuedChatInput input) {
  return <String, dynamic>{
    'id': input.id,
    'input': input.input,
    'displayText': input.displayText,
    if (input.attachments.isNotEmpty)
      'attachments': input.attachments.map((item) => item.toJson()).toList(),
    if (input.turnEconomyMode.trim().isNotEmpty)
      'turnEconomyMode': input.turnEconomyMode,
    if (input.turnMode.trim().isNotEmpty) 'turnMode': input.turnMode,
    if (input.steerPrompt.trim().isNotEmpty) 'steerPrompt': input.steerPrompt,
    if (input.modelRoute.isNotEmpty) 'modelRoute': input.modelRoute.toJson(),
    'thinkingMode': input.thinkingMode.name,
    if (input.inferenceParameters.isNotEmpty)
      'inferenceParameters': input.inferenceParameters,
  };
}

QueuedChatInput queuedChatInputFromRunningCacheJson(Map<String, dynamic> json) {
  return QueuedChatInput(
    id: _int(json['id']),
    input: _string(json['input']),
    displayText: _string(json['displayText']),
    attachments: _list(json['attachments'])
        .map((item) => ChatAttachment.fromJson(_jsonMap(item)))
        .toList(growable: false),
    turnEconomyMode: _string(
      json['turnEconomyMode'],
      fallback: tcTurnEconomyModeOff,
    ),
    turnMode: _string(json['turnMode']),
    steerPrompt: _string(json['steerPrompt']),
    modelRoute: ChatModelRoute.fromJson(_jsonMap(json['modelRoute'])),
    thinkingMode: chatThinkingModeFromName(_string(json['thinkingMode'])),
    inferenceParameters: _doubleMap(json['inferenceParameters']),
  );
}

Map<String, double> _doubleMap(Object? value) {
  final map = _jsonMap(value);
  return map.map((key, item) {
    if (item is num) {
      return MapEntry(key, item.toDouble());
    }
    return MapEntry(key, double.tryParse(item.toString()) ?? 0.0);
  });
}

class RunningChatConversationSnapshot {
  RunningChatConversationSnapshot({
    required this.chatId,
    required this.title,
    required this.workspacePath,
    required this.createdAt,
    required this.updatedAt,
    required this.status,
    required this.activeInput,
    required this.busy,
    required this.modelRoute,
    required this.messages,
    required this.queuedInputs,
  });

  factory RunningChatConversationSnapshot.fromConversation(
      ChatConversation chat) {
    final visibleMessages = chat.messages.length >
            _runningChatCacheMaxMessagesPerConversation
        ? chat.messages.sublist(
            chat.messages.length - _runningChatCacheMaxMessagesPerConversation,
          )
        : List<ChatMessage>.from(chat.messages);
    return RunningChatConversationSnapshot(
      chatId: canonicalChatHistoryId(chat.id),
      title: chat.title,
      workspacePath: chat.workspacePath,
      createdAt: chat.createdAt,
      updatedAt: DateTime.now(),
      status: chat.status,
      activeInput: chat.activeInput,
      busy: chat.busy,
      modelRoute: chat.modelRoute,
      messages: visibleMessages,
      queuedInputs: List<QueuedChatInput>.from(chat.queuedInputs),
    );
  }

  factory RunningChatConversationSnapshot.fromJson(Map<String, dynamic> json) {
    return RunningChatConversationSnapshot(
      chatId: canonicalChatHistoryId(_string(json['chatId'] ?? json['id'])),
      title: _string(json['title'], fallback: 'Chat'),
      workspacePath: _string(json['workspacePath'] ?? json['workspace_path']),
      createdAt: _dateTimeFromCacheJson(json['createdAt']) ?? DateTime.now(),
      updatedAt: _dateTimeFromCacheJson(json['updatedAt']) ?? DateTime.now(),
      status: _string(json['status'], fallback: 'running'),
      activeInput: _string(json['activeInput']),
      busy: json.containsKey('busy') ? _bool(json['busy']) : true,
      modelRoute: ChatModelRoute.fromJson(_jsonMap(json['modelRoute'])),
      messages: _list(json['messages'])
          .map((item) => _chatMessageFromRunningCacheJson(_jsonMap(item)))
          .toList(growable: false),
      queuedInputs: _list(json['queuedInputs'])
          .map((item) => queuedChatInputFromRunningCacheJson(_jsonMap(item)))
          .toList(growable: false),
    );
  }

  final String chatId;
  final String title;
  final String workspacePath;
  final DateTime createdAt;
  final DateTime updatedAt;
  final String status;
  final String activeInput;
  final bool busy;
  final ChatModelRoute modelRoute;
  final List<ChatMessage> messages;
  final List<QueuedChatInput> queuedInputs;

  bool get isUsable => chatId.trim().isNotEmpty;

  Map<String, dynamic> toJson() => <String, dynamic>{
        'chatId': chatId,
        'title': title,
        if (workspacePath.trim().isNotEmpty) 'workspacePath': workspacePath,
        'createdAt': _dateTimeToCacheJson(createdAt),
        'updatedAt': _dateTimeToCacheJson(updatedAt),
        'status': status,
        if (activeInput.trim().isNotEmpty) 'activeInput': activeInput,
        'busy': busy,
        if (modelRoute.isNotEmpty) 'modelRoute': modelRoute.toJson(),
        'messages': messages.map(_chatMessageToRunningCacheJson).toList(),
        if (queuedInputs.isNotEmpty)
          'queuedInputs':
              queuedInputs.map(queuedChatInputToRunningCacheJson).toList(),
      };

  ChatConversation toConversation() {
    final chat = ChatConversation(
      id: chatId,
      title: title.trim().isEmpty ? 'Chat' : title.trim(),
      workspacePath: workspacePath,
      modelRoute: modelRoute,
      status: status.trim().isEmpty ? 'running' : status.trim(),
      createdAt: createdAt,
    )
      ..busy = busy
      ..activeInput = activeInput
      ..queuedInputs = queuedInputs;
    chat.messages.addAll(messages);
    for (final message in chat.messages.reversed) {
      if (message.role == MessageRole.assistant && !message.turnDone) {
        chat.activeAssistant = message;
        break;
      }
    }
    if (chat.activeAssistant == null) {
      for (final message in chat.messages.reversed) {
        if (message.role == MessageRole.assistant) {
          chat.activeAssistant = message;
          break;
        }
      }
    }
    chat.markBodyHydrated();
    return chat;
  }
}

class RunningChatConversationCache {
  RunningChatConversationCache({
    SharedPreferences? preferences,
    this.key = runningChatConversationCachePrefsKey,
    this.maxEntries = 8,
  }) : _preferences = preferences;

  final String key;
  final int maxEntries;
  SharedPreferences? _preferences;

  Future<SharedPreferences> _prefs() async {
    return _preferences ??= await SharedPreferences.getInstance();
  }

  Future<List<RunningChatConversationSnapshot>> load() async {
    final prefs = await _prefs();
    final raw = prefs.getString(key) ?? '';
    if (raw.trim().isEmpty) {
      return const <RunningChatConversationSnapshot>[];
    }
    try {
      final decoded = jsonDecode(raw);
      final map = _jsonMap(decoded);
      final version = _int(map['version']);
      if (version != runningChatConversationCacheSchemaVersion) {
        return const <RunningChatConversationSnapshot>[];
      }
      final snapshots = _list(map['conversations'])
          .map((item) =>
              RunningChatConversationSnapshot.fromJson(_jsonMap(item)))
          .where((snapshot) => snapshot.isUsable)
          .toList(growable: false);
      return snapshots;
    } catch (_) {
      return const <RunningChatConversationSnapshot>[];
    }
  }

  Future<void> save(List<RunningChatConversationSnapshot> snapshots) async {
    final usable = snapshots
        .where((snapshot) => snapshot.isUsable)
        .toList(growable: false)
      ..sort((a, b) => b.updatedAt.compareTo(a.updatedAt));
    final limited = usable.take(maxEntries).toList(growable: false);
    final prefs = await _prefs();
    if (limited.isEmpty) {
      await prefs.remove(key);
      return;
    }
    await prefs.setString(
      key,
      jsonEncode(<String, dynamic>{
        'version': runningChatConversationCacheSchemaVersion,
        'savedAt': _dateTimeToCacheJson(DateTime.now()),
        'conversations': limited.map((item) => item.toJson()).toList(),
      }),
    );
  }

  Future<void> upsert(ChatConversation chat) async {
    final chatId = canonicalChatHistoryId(chat.id);
    if (chatId.isEmpty || !chat.hasLiveWork) {
      await remove(chatId);
      return;
    }
    final existing = await load();
    final next = <RunningChatConversationSnapshot>[
      RunningChatConversationSnapshot.fromConversation(chat),
      ...existing.where((item) => item.chatId != chatId),
    ];
    await save(next);
  }

  Future<void> remove(String chatId) async {
    final normalized = canonicalChatHistoryId(chatId);
    if (normalized.isEmpty) {
      return;
    }
    final existing = await load();
    final next = existing
        .where((snapshot) => snapshot.chatId != normalized)
        .toList(growable: false);
    if (next.length == existing.length) {
      return;
    }
    await save(next);
  }

  Future<void> clear() async {
    final prefs = await _prefs();
    await prefs.remove(key);
  }
}
