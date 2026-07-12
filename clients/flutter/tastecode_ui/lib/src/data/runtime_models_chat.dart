part of 'runtime_models.dart';

enum MessageRole { user, assistant }

enum ConversationElementKind { text, reasoning, tool, ask, steerPrompt }

enum ConversationDisplayMode { auto, codex, lmstudio, vllm }

ConversationDisplayMode normalizeConversationDisplayMode(String value) {
  final normalized = value.trim().toLowerCase().replaceAll('_', '-');
  switch (normalized) {
    case 'lmstudio':
    case 'lm-studio':
    case 'local':
      return ConversationDisplayMode.lmstudio;
    case 'vllm':
    case 'vllm-mlx':
      return ConversationDisplayMode.vllm;
    case 'codex':
    case 'openai':
      return ConversationDisplayMode.codex;
    default:
      return ConversationDisplayMode.auto;
  }
}

ConversationDisplayMode autoFixConversationDisplayMode(String value) {
  final mode = normalizeConversationDisplayMode(value);
  return mode == ConversationDisplayMode.vllm
      ? ConversationDisplayMode.codex
      : mode;
}

String autoFixConversationDisplayValue(String value) {
  if (value.trim().isEmpty) {
    return '';
  }
  return conversationDisplayModeValue(autoFixConversationDisplayMode(value));
}

String conversationDisplayModeValue(ConversationDisplayMode mode) {
  switch (mode) {
    case ConversationDisplayMode.lmstudio:
      return 'lmstudio';
    case ConversationDisplayMode.vllm:
      return 'vllm';
    case ConversationDisplayMode.codex:
      return 'codex';
    case ConversationDisplayMode.auto:
      return 'auto';
  }
}

String previewText(String raw, {int max = 120}) {
  final display = prettyPrintCompactToolCallText(raw);
  final compact = display.contains('\n')
      ? display.trim()
      : display.trim().replaceAll(RegExp(r'\s+'), ' ');
  if (compact.length <= max) {
    return compact;
  }
  return '${compact.substring(0, max).trim()}...';
}

@visibleForTesting
String prettyPrintCompactToolCallText(String raw) {
  final trimmed = raw.trim();
  if (trimmed.isEmpty || trimmed.contains('\n')) {
    return trimmed;
  }
  final prettyJson = _prettyPrintCompactJson(trimmed);
  if (prettyJson.isNotEmpty) {
    return prettyJson;
  }
  return _prettyPrintCompactToolXml(trimmed);
}

String _prettyPrintCompactJson(String trimmed) {
  final startsJson = trimmed.startsWith('{') || trimmed.startsWith('[');
  if (!startsJson) {
    return '';
  }
  try {
    final decoded = jsonDecode(trimmed);
    return const JsonEncoder.withIndent('  ').convert(decoded);
  } catch (_) {
    return '';
  }
}

String _prettyPrintCompactToolXml(String trimmed) {
  if (!RegExp(r'<\s*/?\s*(tool_call|function|arguments|tool|name)\b')
      .hasMatch(trimmed)) {
    return trimmed;
  }
  var formatted = trimmed
      .replaceAllMapped(RegExp(r'>\s*<'), (_) => '>\n<')
      .replaceAllMapped(RegExp(r'(<arguments[^>]*>)\s*({)'), (match) {
    return '${match.group(1)}\n${match.group(2)}';
  }).replaceAllMapped(RegExp(r'(})\s*(</arguments>)'), (match) {
    return '${match.group(1)}\n${match.group(2)}';
  });

  final lines = formatted.split('\n');
  var indent = 0;
  final output = <String>[];
  for (final rawLine in lines) {
    final line = rawLine.trim();
    if (line.isEmpty) {
      continue;
    }
    final closes = RegExp(r'^</').hasMatch(line);
    if (closes) {
      indent = math.max(0, indent - 1);
    }
    output.add('${''.padLeft(indent * 2)}$line');
    final opens = RegExp(r'^<[^!?/][^>]*>$').hasMatch(line) &&
        !RegExp(r'/\s*>$').hasMatch(line) &&
        !RegExp(r'</[^>]+>$').hasMatch(line);
    if (opens) {
      indent += 1;
    }
  }
  return output.join('\n');
}

int displayContextUsed({required int used, required int max}) {
  if (max > 0 && used > max) {
    return max;
  }
  return used < 0 ? 0 : used;
}

class ChatModelRoute {
  const ChatModelRoute({
    this.providerId = '',
    this.providerLabel = '',
    this.model = '',
    this.baseUrl = '',
    this.modelProfileId = '',
    this.toolCallParser = '',
  });

  factory ChatModelRoute.fromJson(Map<String, dynamic> json) {
    final nested = _jsonMap(json['modelRoute'] ?? json['route']);
    final source = nested.isNotEmpty ? nested : json;
    return ChatModelRoute(
      providerId: _string(
          source['providerId'] ?? source['provider'] ?? source['provider_id']),
      providerLabel: _string(source['providerLabel'] ??
          source['providerName'] ??
          source['provider_label'] ??
          source['provider_name']),
      model: _string(source['model']),
      baseUrl:
          _string(source['baseUrl'] ?? source['baseURL'] ?? source['base_url']),
      modelProfileId:
          _string(source['modelProfileId'] ?? source['model_profile_id']),
      toolCallParser:
          _string(source['toolCallParser'] ?? source['tool_call_parser']),
    );
  }

  static const empty = ChatModelRoute();

  final String providerId;
  final String providerLabel;
  final String model;
  final String baseUrl;
  final String modelProfileId;
  final String toolCallParser;

  bool get isEmpty =>
      providerId.trim().isEmpty &&
      providerLabel.trim().isEmpty &&
      model.trim().isEmpty &&
      baseUrl.trim().isEmpty &&
      modelProfileId.trim().isEmpty;

  bool get isNotEmpty => !isEmpty;

  String get displayLabel {
    final provider = providerLabel.trim().isNotEmpty
        ? providerLabel.trim()
        : providerId.trim();
    final modelName = model.trim();
    if (provider.isEmpty) {
      return modelName;
    }
    if (modelName.isEmpty) {
      return provider;
    }
    return '$provider • $modelName';
  }

  Map<String, dynamic> toJson() {
    return <String, dynamic>{
      if (providerId.trim().isNotEmpty) 'providerId': providerId.trim(),
      if (providerLabel.trim().isNotEmpty)
        'providerLabel': providerLabel.trim(),
      if (model.trim().isNotEmpty) 'model': model.trim(),
      if (baseUrl.trim().isNotEmpty) 'baseUrl': baseUrl.trim(),
      if (modelProfileId.trim().isNotEmpty)
        'modelProfileId': modelProfileId.trim(),
      if (toolCallParser.trim().isNotEmpty)
        'toolCallParser': toolCallParser.trim(),
    };
  }

  ChatModelRoute copyWith({
    String? providerId,
    String? providerLabel,
    String? model,
    String? baseUrl,
    String? modelProfileId,
    String? toolCallParser,
  }) {
    return ChatModelRoute(
      providerId: providerId ?? this.providerId,
      providerLabel: providerLabel ?? this.providerLabel,
      model: model ?? this.model,
      baseUrl: baseUrl ?? this.baseUrl,
      modelProfileId: modelProfileId ?? this.modelProfileId,
      toolCallParser: toolCallParser ?? this.toolCallParser,
    );
  }

  @override
  bool operator ==(Object other) {
    return other is ChatModelRoute &&
        other.providerId == providerId &&
        other.providerLabel == providerLabel &&
        other.model == model &&
        other.baseUrl == baseUrl &&
        other.modelProfileId == modelProfileId &&
        other.toolCallParser == toolCallParser;
  }

  @override
  int get hashCode => Object.hash(
        providerId,
        providerLabel,
        model,
        baseUrl,
        modelProfileId,
        toolCallParser,
      );
}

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

bool chatVisibleInProjectHistory(ChatConversation chat) {
  return !chat.isReusableEmptyChat;
}

bool isTerminalConversationStatus(String status) {
  switch (status.trim().toLowerCase()) {
    case 'ready':
    case 'error':
    case 'stopped':
    case 'chat load failed':
      return true;
    default:
      return false;
  }
}

String canonicalChatHistoryId(String value) {
  var id = value.trim();
  for (final extension in const ['.jsonl', '.json']) {
    if (id.endsWith(extension)) {
      id = id.substring(0, id.length - extension.length);
      break;
    }
  }
  for (final marker in const ['.rot-', '.r']) {
    final index = id.lastIndexOf(marker);
    if (index > 0 && index + marker.length < id.length) {
      final suffix = id.substring(index + marker.length);
      if (RegExp(r'^\d+$').hasMatch(suffix)) {
        id = id.substring(0, index);
        break;
      }
    }
  }
  return id.trim();
}

String canonicalProjectChatHistoryId(String chatId) =>
    canonicalChatHistoryId(chatId);

List<ProjectChatHistoryItem> filterArchivedChatHistory(
  Iterable<ProjectChatHistoryItem> history,
  Set<String> archivedIds,
) {
  return dedupeProjectChatHistory(
    _filterArchivedChatHistoryEntries(history, archivedIds),
  );
}

Iterable<ProjectChatHistoryItem> _filterArchivedChatHistoryEntries(
  Iterable<ProjectChatHistoryItem> history,
  Set<String> archivedIds,
) sync* {
  final archivedLogicalIds = {
    for (final id in archivedIds)
      if (canonicalChatHistoryId(id).isNotEmpty) canonicalChatHistoryId(id),
  };
  for (final item in history) {
    final chatId = canonicalProjectChatHistoryId(item.chatId);
    final sessionGroupId = canonicalProjectChatHistoryId(item.sessionGroupId);
    if (archivedLogicalIds.contains(chatId) ||
        archivedLogicalIds.contains(sessionGroupId)) {
      continue;
    }
    yield item;
  }
}

List<ProjectChatHistoryItem> dedupeProjectChatHistory(
  Iterable<ProjectChatHistoryItem> history,
) {
  final byId = <String, ProjectChatHistoryItem>{};
  final firstIndexById = <String, int>{};
  final aliasToId = <String, String>{};
  var index = 0;
  for (final item in history) {
    final chatId = canonicalProjectChatHistoryId(item.chatId);
    final sessionGroupId = canonicalProjectChatHistoryId(item.sessionGroupId);
    final primaryId = sessionGroupId.isNotEmpty ? sessionGroupId : chatId;
    if (primaryId.isEmpty) {
      index++;
      continue;
    }
    final aliases = <String>{
      primaryId,
      if (chatId.isNotEmpty) chatId,
      if (sessionGroupId.isNotEmpty) sessionGroupId,
    };
    final id = aliases
            .map((alias) => aliasToId[alias])
            .whereType<String>()
            .firstOrNull ??
        primaryId;
    final normalized = item.copyWith(chatId: id, sessionGroupId: id);
    final existing = byId[id];
    firstIndexById.putIfAbsent(id, () => index);
    if (existing == null || _projectHistoryItemIsBetter(normalized, existing)) {
      byId[id] = normalized;
    }
    for (final alias in aliases) {
      aliasToId[alias] = id;
    }
    index++;
  }
  final items = byId.entries.toList();
  items.sort((a, b) {
    final byOriginalIndex =
        (firstIndexById[a.key] ?? 0).compareTo(firstIndexById[b.key] ?? 0);
    if (byOriginalIndex != 0) {
      return byOriginalIndex;
    }
    return a.key.compareTo(b.key);
  });
  return [for (final entry in items) entry.value];
}

bool _projectHistoryItemIsBetter(
  ProjectChatHistoryItem candidate,
  ProjectChatHistoryItem existing,
) {
  if (candidate.running != existing.running) {
    return candidate.running;
  }
  if (candidate.active != existing.active) {
    return candidate.active;
  }
  final byActivity = candidate.updatedAt.compareTo(existing.updatedAt);
  if (byActivity != 0) {
    return byActivity > 0;
  }
  final byCreated = candidate.createdAt.compareTo(existing.createdAt);
  if (byCreated != 0) {
    return byCreated > 0;
  }
  if (candidate.messageCount != existing.messageCount) {
    return candidate.messageCount > existing.messageCount;
  }
  return candidate.preview.length > existing.preview.length;
}

String? projectArchiveNextActiveChatId({
  required String archivedChatId,
  required String activeChatBeforeArchive,
  required bool activeChatStillExists,
}) {
  final archived = canonicalChatHistoryId(archivedChatId);
  final previous = canonicalChatHistoryId(activeChatBeforeArchive);
  if (archived.isEmpty || previous.isEmpty || archived == previous) {
    return null;
  }
  return activeChatStillExists ? previous : null;
}

List<ProjectChatHistoryItem> mergeProjectChatHistory({
  required Iterable<ProjectChatHistoryItem> local,
  required Iterable<ProjectChatHistoryItem> saved,
  Set<String> archivedIds = const <String>{},
}) {
  final visibleLocal =
      _filterArchivedChatHistoryEntries(local, archivedIds).toList();
  final dedupedLocal = dedupeProjectChatHistory(visibleLocal);
  final visibleSaved =
      _filterArchivedChatHistoryEntries(saved, archivedIds).toList();
  final savedWithoutLocalMirrors = <ProjectChatHistoryItem>[
    for (final item in visibleSaved)
      if (!_savedHistoryMirrorsLiveLocalChat(item, dedupedLocal)) item,
  ];
  return sortProjectChatHistoryByCreatedDesc(
    dedupeProjectChatHistory([
      ...dedupedLocal,
      ...savedWithoutLocalMirrors,
    ]),
  );
}

List<ProjectChatHistoryItem> sortProjectChatHistoryByCreatedDesc(
  Iterable<ProjectChatHistoryItem> history,
) {
  final sorted = history.toList();
  sorted.sort((a, b) {
    final byCreated = b.createdAt.compareTo(a.createdAt);
    if (byCreated != 0) {
      return byCreated;
    }
    final byLocal = _localChatSortRank(a).compareTo(_localChatSortRank(b));
    if (byLocal != 0) {
      return byLocal;
    }
    final byLocalId = _compareLocalChatIdsDesc(a.chatId, b.chatId);
    if (byLocalId != 0) {
      return byLocalId;
    }
    return b.chatId.compareTo(a.chatId);
  });
  return sorted;
}

List<ProjectChatHistoryItem> sortProjectChatHistoryByTimestampDesc(
  Iterable<ProjectChatHistoryItem> history,
) {
  final sorted = history.toList();
  sorted.sort((a, b) {
    final byUpdated = b.updatedAt.compareTo(a.updatedAt);
    if (byUpdated != 0) {
      return byUpdated;
    }
    final byCreated = b.createdAt.compareTo(a.createdAt);
    if (byCreated != 0) {
      return byCreated;
    }
    final byLocal = _localChatSortRank(a).compareTo(_localChatSortRank(b));
    if (byLocal != 0) {
      return byLocal;
    }
    final byLocalId = _compareLocalChatIdsDesc(a.chatId, b.chatId);
    if (byLocalId != 0) {
      return byLocalId;
    }
    return b.chatId.compareTo(a.chatId);
  });
  return sorted;
}

int _compareLocalChatIdsDesc(String a, String b) {
  final parsedA = _parseLocalChatId(a);
  final parsedB = _parseLocalChatId(b);
  if (parsedA == null || parsedB == null) {
    return 0;
  }
  final byTimestamp = parsedB.timestamp.compareTo(parsedA.timestamp);
  if (byTimestamp != 0) {
    return byTimestamp;
  }
  return parsedB.sequence.compareTo(parsedA.sequence);
}

({int timestamp, int sequence})? _parseLocalChatId(String value) {
  final match = RegExp(r'^local-(\d+)-(\d+)$').firstMatch(value.trim());
  if (match == null) {
    return null;
  }
  final timestamp = int.tryParse(match.group(1) ?? '');
  final sequence = int.tryParse(match.group(2) ?? '');
  if (timestamp == null || sequence == null) {
    return null;
  }
  return (timestamp: timestamp, sequence: sequence);
}

int _localChatSortRank(ProjectChatHistoryItem item) {
  return item.chatId.trim().startsWith('local-') ? 0 : 1;
}

bool _savedHistoryMirrorsLiveLocalChat(
  ProjectChatHistoryItem saved,
  Iterable<ProjectChatHistoryItem> local,
) {
  final savedId = saved.chatId.trim();
  if (savedId.isEmpty || savedId.startsWith('local-')) {
    return false;
  }
  for (final candidate in local) {
    final candidateId = candidate.chatId.trim();
    if (!candidateId.startsWith('local-') ||
        candidateId == savedId ||
        candidate.userCount <= 0 ||
        saved.userCount <= 0) {
      continue;
    }
    // A running local chat may receive a persisted server id/fork snapshot
    // before the UI has learned the durable id. While that turn is active the
    // local row can have a stale/generated title or lower assistant/message
    // counts than the saved row, so exact title + count matching is too strict
    // and lets the same active session appear twice in the sidebar. Prefer the
    // live local row when the saved snapshot looks like the same in-flight turn.
    if ((candidate.running || candidate.active || saved.running) &&
        _savedHistoryMirrorsRunningLocalChat(saved, candidate)) {
      return true;
    }
    if (_normalizedHistoryText(candidate.title) !=
        _normalizedHistoryText(saved.title)) {
      continue;
    }
    if (candidate.userCount != saved.userCount) {
      continue;
    }
    if (_savedHistoryMirrorsCompletedLocalChat(saved, candidate)) {
      return true;
    }
  }
  return false;
}

bool _savedHistoryMirrorsRunningLocalChat(
  ProjectChatHistoryItem saved,
  ProjectChatHistoryItem local,
) {
  final sameCreatedWindow =
      _historyTimesLookPaired(saved.createdAt, local.createdAt);
  final sameUpdatedWindow =
      _historyTimesLookPaired(saved.updatedAt, local.updatedAt);
  final hasComparableTime =
      _historyComparableTimeKnown(saved.createdAt, local.createdAt) ||
          _historyComparableTimeKnown(saved.updatedAt, local.updatedAt);
  if (hasComparableTime && !sameCreatedWindow && !sameUpdatedWindow) {
    return false;
  }
  if (!_historyCountsLookRelated(saved.userCount, local.userCount)) {
    return false;
  }
  if (_historyTextLooksRelated(saved, local)) {
    return true;
  }
  // During the first streamed turn, one side may still have a placeholder title
  // or an empty preview. If the row is explicitly active/running and the turn
  // counts line up in the same creation window, treat it as the same session.
  return sameCreatedWindow &&
      (saved.running || local.running || local.active) &&
      saved.turnCount <= local.turnCount + 1 &&
      local.turnCount <= saved.turnCount + 1;
}

bool _savedHistoryMirrorsCompletedLocalChat(
  ProjectChatHistoryItem saved,
  ProjectChatHistoryItem local,
) {
  if (!_historyTimesLookPaired(saved.createdAt, local.createdAt)) {
    return false;
  }
  if (saved.messageCount == 0 || local.messageCount == 0) {
    return false;
  }
  if (saved.messageCount < local.messageCount) {
    return false;
  }
  if (saved.assistantCount < local.assistantCount) {
    return false;
  }
  return true;
}

bool _historyTimesLookPaired(DateTime saved, DateTime local) {
  if (!_historyComparableTimeKnown(saved, local)) {
    return false;
  }
  return saved.difference(local).abs() <= const Duration(minutes: 10);
}

bool _historyComparableTimeKnown(DateTime saved, DateTime local) {
  return saved.millisecondsSinceEpoch > 0 && local.millisecondsSinceEpoch > 0;
}

bool _historyCountsLookRelated(int a, int b) {
  if (a <= 0 || b <= 0) {
    return false;
  }
  return (a - b).abs() <= 1;
}

bool _historyTextLooksRelated(
  ProjectChatHistoryItem a,
  ProjectChatHistoryItem b,
) {
  final aTexts = _historyComparableTexts(a);
  final bTexts = _historyComparableTexts(b);
  for (final left in aTexts) {
    for (final right in bTexts) {
      if (left == right) {
        return true;
      }
      final shortest = left.length < right.length ? left : right;
      final longest = left.length < right.length ? right : left;
      if (shortest.length >= 16 && longest.contains(shortest)) {
        return true;
      }
    }
  }
  return false;
}

Set<String> _historyComparableTexts(ProjectChatHistoryItem item) {
  return {
    _normalizedHistoryText(item.title),
    _normalizedHistoryText(item.preview),
    _normalizedHistoryText(item.promptSummary),
  }.where((text) => text.isNotEmpty && text != 'chat history').toSet();
}

String _normalizedHistoryText(String value) {
  return value.trim().replaceAll(RegExp(r'\s+'), ' ').toLowerCase();
}

String chatEndUserDisplayText(String text, {String fallback = ''}) {
  final trimmed = text.trim();
  final compact = trimmed.replaceAll(RegExp(r'\s+'), ' ');
  for (final pattern in const [
    r'^Start brainstorming:\s*(.+)$',
    r'^Start live AutoByTaste mode:\s*(.+)$',
    r'^Start AutoByTaste workflow:\s*(.+)$',
    // Backward compatibility for existing chat history entries.
    r'^Start live AutoByTaste mode:\s*(.+)$',
    r'^Start AutoByTaste workflow:\s*(.+)$',
  ]) {
    final match = RegExp(pattern, caseSensitive: false).firstMatch(compact);
    final prompt = match?.group(1)?.trim() ?? '';
    if (prompt.isNotEmpty) {
      return prompt;
    }
  }
  final fallbackCompact = fallback.trim().replaceAll(RegExp(r'\s+'), ' ');
  if (compact == 'Start brainstorming' ||
      compact == 'Start live AutoByTaste mode' ||
      compact == 'Start AutoByTaste workflow' ||
      compact == 'Start live AutoByTaste mode' ||
      compact == 'Start AutoByTaste workflow') {
    return fallbackCompact;
  }
  return trimmed;
}

String chatHistoryDisplayTitle(String title,
    {String fallback = 'Chat history'}) {
  final displayText = chatEndUserDisplayText(title, fallback: fallback);
  if (displayText.isNotEmpty) {
    return previewText(displayText, max: 72);
  }
  final fallbackText = chatEndUserDisplayText(fallback);
  return fallbackText.isEmpty
      ? 'Chat history'
      : previewText(fallbackText, max: 72);
}

bool _isIdentifierHistoryTitle(String title, String chatId) {
  final normalizedTitle = title.trim();
  final normalizedId = chatId.trim();
  return normalizedTitle.isNotEmpty &&
      normalizedId.isNotEmpty &&
      normalizedTitle == normalizedId;
}

class ConversationElement {
  ConversationElement.text(String text, {DateTime? startedAt})
      : kind = ConversationElementKind.text,
        toolKey = '',
        _textBuffer = StringBuffer(text),
        _textCache = text,
        tool = null,
        ask = null,
        startedAt = startedAt ?? DateTime.now();

  ConversationElement.reasoning(String text, {DateTime? startedAt})
      : kind = ConversationElementKind.reasoning,
        toolKey = '',
        _textBuffer = StringBuffer(text),
        _textCache = text,
        tool = null,
        ask = null,
        startedAt = startedAt ?? DateTime.now();

  ConversationElement.steerPrompt(String text, {DateTime? startedAt})
      : kind = ConversationElementKind.steerPrompt,
        toolKey = '',
        _textBuffer = StringBuffer(text),
        _textCache = text,
        tool = null,
        ask = null,
        startedAt = startedAt ?? DateTime.now();

  ConversationElement.tool(RuntimeTool value, {DateTime? startedAt})
      : kind = ConversationElementKind.tool,
        toolKey = value.key,
        _textBuffer = StringBuffer(),
        _textCache = '',
        tool = value,
        ask = null,
        startedAt = startedAt ?? value.createdAt ?? DateTime.now();

  ConversationElement.ask(RuntimeAsk value, {DateTime? startedAt})
      : kind = ConversationElementKind.ask,
        toolKey = '',
        _textBuffer = StringBuffer(),
        _textCache = '',
        tool = null,
        ask = value,
        startedAt = startedAt ?? DateTime.now();

  final ConversationElementKind kind;
  final String toolKey;
  final DateTime startedAt;
  DateTime? completedAt;
  StringBuffer _textBuffer;
  String? _textCache;
  RuntimeTool? tool;
  RuntimeAsk? ask;

  String get text => _textCache ??= _textBuffer.toString();

  Duration? get completedDuration {
    final end = completedAt;
    if (end == null) {
      return null;
    }
    final duration = end.difference(startedAt);
    return duration.isNegative ? Duration.zero : duration;
  }

  void markCompleted([DateTime? at]) {
    completedAt ??= at ?? DateTime.now();
  }

  set text(String value) {
    _textBuffer = StringBuffer(value);
    _textCache = value;
  }

  void appendText(String value) {
    if (value.isEmpty) {
      return;
    }
    _textBuffer.write(value);
    _textCache = null;
  }
}

class ChatMessage {
  ChatMessage.user(
    String text, {
    DateTime? startedAt,
    List<ChatAttachment> attachments = const [],
    this.thinkingMode = ChatThinkingMode.general,
    this.hasExplicitThinkingMode = false,
    this.finishReason = '',
  })  : role = MessageRole.user,
        attachments = List<ChatAttachment>.unmodifiable(attachments),
        conversationDisplayMode = ConversationDisplayMode.codex,
        toolCallParser = '',
        _textBuffer = StringBuffer(text),
        _textCache = text,
        _reasoningBuffer = StringBuffer(),
        _reasoningCache = '',
        turnDone = true,
        startedAt = startedAt ?? DateTime.now() {
    completedAt = this.startedAt;
  }

  ChatMessage.assistant(String text,
      {this.turnDone = true,
      DateTime? startedAt,
      this.conversationDisplayMode = ConversationDisplayMode.codex,
      this.toolCallParser = '',
      String reasoningText = '',
      this.finishReason = ''})
      : role = MessageRole.assistant,
        attachments = const [],
        _textBuffer = StringBuffer(text),
        _textCache = text,
        _reasoningBuffer = StringBuffer(reasoningText),
        _reasoningCache = reasoningText,
        thinkingMode = ChatThinkingMode.general,
        hasExplicitThinkingMode = false,
        startedAt = startedAt ?? DateTime.now() {
    if (turnDone) {
      completedAt = this.startedAt;
    }
  }

  final MessageRole role;
  final DateTime startedAt;
  final List<ChatAttachment> attachments;
  final ConversationDisplayMode conversationDisplayMode;
  final String toolCallParser;
  final ChatThinkingMode thinkingMode;
  final bool hasExplicitThinkingMode;
  StringBuffer _textBuffer;
  String? _textCache;
  final StringBuffer _reasoningBuffer;
  String? _reasoningCache;
  int _renderRevision = 0;
  List<ConversationElement>? _displayElementsCache;
  String? _copyTextCache;
  bool turnDone;
  DateTime? completedAt;
  DateTime? _reasoningEndedAt;
  final tools = <String, RuntimeTool>{};
  final asks = <RuntimeAsk>[];
  final elements = <ConversationElement>[];
  RuntimeWorkforce? workforce;
  TurnToolSummary? turnSummary;
  bool turnChangesReverted = false;
  bool turnChangeActionRunning = false;
  String turnChangeActionError = '';
  String finishReason;
  String activity = '';
  int ttftMs = 0;
  double tokensPerSecond = 0.0;

  String get text => _textCache ??= _textBuffer.toString();

  String get reasoningText => _reasoningCache ??= _reasoningBuffer.toString();

  bool get usesLMStudioConversationDisplay =>
      conversationDisplayMode == ConversationDisplayMode.lmstudio;

  bool get usesVLLMConversationDisplay =>
      conversationDisplayMode == ConversationDisplayMode.vllm;

  set text(String value) {
    _textBuffer = StringBuffer(value);
    _textCache = value;
    _markRenderDirty();
  }

  int get renderRevision => _renderRevision;

  void _markRenderDirty() {
    _renderRevision++;
    _displayElementsCache = null;
    _copyTextCache = null;
  }

  String get copyText {
    final cached = _copyTextCache;
    if (cached != null) {
      return cached;
    }
    final seenLMStudioText = <String>[];
    final segments = <String>[];
    final elementsForCopy = displayElements;
    for (var index = 0; index < elementsForCopy.length; index++) {
      final element = elementsForCopy[index];
      if (element.kind != ConversationElementKind.text) {
        continue;
      }
      final segment = element.text;
      if (segment.trim().isEmpty) {
        continue;
      }
      var copySegment = segment;
      if (usesLMStudioConversationDisplay) {
        copySegment =
            dedupeLMStudioRepeatedAssistantText(segment, seenLMStudioText);
        rememberLMStudioRepeatedAssistantText(segment, seenLMStudioText);
        if (copySegment.trim().isEmpty) {
          continue;
        }
      } else {
        seenLMStudioText.add(copySegment);
      }
      segments.add(copySegment.trim());
    }
    final value = segments.join('\n\n').trim();
    if (value.isNotEmpty) {
      return _copyTextCache = value;
    }
    return _copyTextCache = usesLMStudioConversationDisplay ? '' : text.trim();
  }

  Duration elapsed([DateTime? now]) {
    if (_reasoningEndedAt != null && reasoningText.trim().isNotEmpty) {
      final duration = _reasoningEndedAt!.difference(startedAt);
      return duration.isNegative ? Duration.zero : duration;
    }
    final end = completedAt ?? now ?? DateTime.now();
    final duration = end.difference(startedAt);
    return duration.isNegative ? Duration.zero : duration;
  }

  void markTurnDone([DateTime? at]) {
    turnDone = true;
    completedAt ??= at ?? DateTime.now();
    _finishActiveReasoning(completedAt);
    if (_reasoningEndedAt == null && reasoningText.trim().isNotEmpty) {
      _reasoningEndedAt = completedAt;
    }
    activity = '';
    finishRunningTools();
  }

  void setActivity(String value) {
    final compact = value.trim().replaceAll(RegExp(r'\s+'), ' ');
    if (activity == compact) {
      return;
    }
    activity = compact;
    _markRenderDirty();
  }

  void finishRunningTools() {
    var changed = false;
    for (final entry in tools.entries.toList()) {
      final tool = entry.value;
      if (!tool.running) {
        continue;
      }
      final finished = tool.copyWith(running: false);
      tools[entry.key] = finished;
      for (final element in elements) {
        if (element.kind == ConversationElementKind.tool &&
            element.toolKey == entry.key) {
          element.tool = finished;
        }
      }
      changed = true;
    }
    if (changed) {
      _markRenderDirty();
    }
  }

  void setFinishReason(String value) {
    final normalized = value.trim();
    if (normalized.isEmpty || normalized == finishReason) {
      return;
    }
    finishReason = normalized;
    _markRenderDirty();
  }

  void _finishActiveReasoning([DateTime? at]) {
    final last = elements.isEmpty ? null : elements.last;
    if (last != null && last.kind == ConversationElementKind.reasoning) {
      last.markCompleted(at);
    }
  }

  List<ConversationElement> get displayElements {
    final cached = _displayElementsCache;
    if (cached != null) {
      return cached;
    }
    final value = elements.isNotEmpty
        ? _normalisedConversationElementsForDisplay(
            elements,
            conversationDisplayMode,
            toolCallParser,
          )
        : _fallbackConversationElementsForDisplay(this);
    return _displayElementsCache = value;
  }

  void appendText(String value) {
    if (value.isEmpty) {
      return;
    }
    _finishActiveReasoning();
    final target = elements.isEmpty ? null : elements.last;
    final needsTurnBreak = target != null &&
        target.kind != ConversationElementKind.text &&
        text.trim().isNotEmpty &&
        !text.endsWith('\n') &&
        !value.startsWith('\n');
    final bufferValue = needsTurnBreak ? '\n$value' : value;
    _textBuffer.write(bufferValue);
    _textCache = null;
    if (target != null && target.kind == ConversationElementKind.text) {
      var textToAppend = value;
      if (usesVLLMConversationDisplay && value.startsWith(target.text)) {
        textToAppend = value.substring(target.text.length);
      }
      target.appendText(textToAppend);
      _markRenderDirty();
      return;
    }
    elements.add(ConversationElement.text(value));
    _markRenderDirty();
  }

  void appendReasoning(String value) {
    if (value.trim().isEmpty) {
      return;
    }
    _reasoningBuffer.write(value);
    _reasoningCache = null;
    final last = elements.isEmpty ? null : elements.last;
    if (last != null && last.kind == ConversationElementKind.reasoning) {
      last.appendText(value);
      _markRenderDirty();
      return;
    }
    final reasoningElement = ConversationElement.reasoning(value);
    if (usesVLLMConversationDisplay &&
        !elements.any(
          (element) => element.kind == ConversationElementKind.reasoning,
        )) {
      final firstNonInitialTextIndex = elements.indexWhere(
        (element) => element.kind != ConversationElementKind.text,
      );
      final insertIndex = firstNonInitialTextIndex == -1
          ? elements.length
          : firstNonInitialTextIndex;
      if (insertIndex > 0) {
        elements.insert(0, reasoningElement);
        _markRenderDirty();
        return;
      }
    }
    elements.add(reasoningElement);
    _markRenderDirty();
  }

  void appendSteerPrompt(String value) {
    if (value.trim().isEmpty) {
      return;
    }
    _finishActiveReasoning();
    elements.add(ConversationElement.steerPrompt(value));
    _markRenderDirty();
  }

  void setText(String value) {
    text = value;
    if (value.trim().isEmpty) {
      return;
    }
    _finishActiveReasoning();
    elements.add(ConversationElement.text(value));
    _markRenderDirty();
  }

  void insertTextBeforeToolsWhenEmpty(String value) {
    if (value.trim().isEmpty) {
      return;
    }
    _finishActiveReasoning();
    if (text.trim().isNotEmpty) {
      appendText(value);
      return;
    }
    text = value;
    var insertIndex = 0;
    while (insertIndex < elements.length &&
        elements[insertIndex].kind == ConversationElementKind.reasoning) {
      insertIndex++;
    }
    if (insertIndex < elements.length &&
        elements[insertIndex].kind == ConversationElementKind.text) {
      elements[insertIndex].text = value + elements[insertIndex].text;
      _markRenderDirty();
      return;
    }
    elements.insert(insertIndex, ConversationElement.text(value));
    _markRenderDirty();
  }

  void upsertTool(RuntimeTool tool) {
    var previousKey = tool.key;
    var previous = tools[previousKey];
    if (previous == null) {
      final equivalentKey = _findEquivalentRuntimeToolKey(tools, tool);
      if (equivalentKey != null) {
        previousKey = equivalentKey;
        previous = tools[equivalentKey];
        if (previous != null && previous.id.trim().isNotEmpty) {
          tool = tool.copyWith(id: previous.id);
        }
      }
    }
    final merged = mergeRuntimeTool(previous, tool);
    final newKey = merged.key;
    if (previousKey != newKey && previous != null) {
      tools.remove(previousKey);
    }
    // If the tool now has an ID (key differs from name), check for an existing
    // element by name.  In-stream tool events often arrive without an id, so
    // the element is created under the name key; when the done event later
    // provides the same tool with an id, we want to update in place rather than
    // add a duplicate element.
    final existing = tools[newKey];
    final elementByKey = existing != null;
    if (!elementByKey && newKey != merged.name) {
      final nameKeyPrevious = tools[merged.name];
      if (nameKeyPrevious != null &&
          _runtimeToolCanMergeEquivalent(nameKeyPrevious, tool)) {
        // The tool was previously stored under its name only.  Migrate the
        // entry to the new ID-based key and find the existing element so we
        // can update it in place.
        tools.remove(merged.name);
        tools[newKey] = merged;
        for (var i = 0; i < elements.length; i += 1) {
          final element = elements[i];
          if (element.kind == ConversationElementKind.tool &&
              element.toolKey == merged.name) {
            final replacement = ConversationElement.tool(
              merged,
              startedAt: element.startedAt,
            )..completedAt = element.completedAt;
            elements[i] = replacement;
            _markRenderDirty();
            return;
          }
        }
      }
    }
    tools[newKey] = merged;
    _finishActiveReasoning();
    for (var i = 0; i < elements.length; i += 1) {
      final element = elements[i];
      if (element.kind == ConversationElementKind.tool &&
          (element.toolKey == newKey ||
              element.toolKey == previousKey ||
              (previous != null &&
                  newKey != merged.name &&
                  element.toolKey == merged.name))) {
        final replacement = ConversationElement.tool(
          merged,
          startedAt: element.startedAt,
        )..completedAt = element.completedAt;
        elements[i] = replacement;
        _markRenderDirty();
        return;
      }
    }
    elements.add(ConversationElement.tool(merged));
    _markRenderDirty();
  }

  void appendAsk(RuntimeAsk ask) {
    asks.add(ask);
    _finishActiveReasoning();
    elements.add(ConversationElement.ask(ask));
    _markRenderDirty();
  }
}

String? _findEquivalentRuntimeToolKey(
  Map<String, RuntimeTool> tools,
  RuntimeTool incoming,
) {
  final incomingIdentity = _runtimeToolInputIdentity(incoming);
  if (incomingIdentity.isEmpty) {
    return null;
  }
  for (final entry in tools.entries) {
    final existing = entry.value;
    if (existing.name.trim() != incoming.name.trim()) {
      continue;
    }
    if (!_runtimeToolCanMergeEquivalent(existing, incoming)) {
      continue;
    }
    if (_runtimeToolInputIdentity(existing) == incomingIdentity) {
      return entry.key;
    }
  }
  return null;
}

bool _runtimeToolCanMergeEquivalent(
    RuntimeTool existing, RuntimeTool incoming) {
  if (existing.id.trim().isNotEmpty &&
      incoming.id.trim().isNotEmpty &&
      existing.id.trim() == incoming.id.trim()) {
    return true;
  }
  return existing.running;
}

bool _runtimeToolHasDisplayData(RuntimeTool? tool) {
  if (tool == null) {
    return false;
  }
  return !tool.running ||
      tool.input.trim().isNotEmpty ||
      tool.output.trim().isNotEmpty ||
      tool.imagePaths.isNotEmpty ||
      tool.imageUrls.isNotEmpty ||
      tool.displayMetadata != null ||
      tool.isError;
}

String _runtimeToolInputIdentity(RuntimeTool tool) {
  final input = tool.input.trim();
  if (input.isEmpty) {
    return '';
  }
  try {
    return jsonEncode(jsonDecode(input));
  } catch (_) {
    return input.replaceAll(RegExp(r'\s+'), ' ');
  }
}

List<ConversationElement> _normalisedConversationElementsForDisplay(
  List<ConversationElement> source,
  ConversationDisplayMode displayMode,
  String toolCallParser,
) {
  var changed = false;
  final out = <ConversationElement>[];
  final textRun = StringBuffer();

  void addDisplayElement(ConversationElement element) {
    if (element.kind == ConversationElementKind.tool &&
        !_runtimeToolHasDisplayData(element.tool)) {
      changed = true;
      return;
    }
    // Global dedup: skip reasoning or text that already appears in out
    // with matching content.  vLLM can emit the same reasoning content
    // both as an explicit reasoning event and embedded in text via
    // <think> tags, and identically worded text can appear on both
    // sides of a <think> block when the model restates itself after
    // internal reasoning.
    //
    // Reasoning is scanned across the entire out list (vLLM sends
    // reasoning at the start of a turn and should never repeat it).
    // Text scanning also walks back through reasoning elements but
    // stops at tool boundaries so that legitimate text repetition
    // after a tool is preserved.
    if (element.text.trim().isNotEmpty) {
      final newText = element.text.trim();
      final scanAll = element.kind == ConversationElementKind.reasoning;
      for (var i = out.length - 1; i >= 0; i--) {
        final existing = out[i];
        if (existing.kind == ConversationElementKind.tool) {
          break;
        }
        if (existing.kind != element.kind) {
          continue;
        }
        final existingText = existing.text.trim();
        if (existingText == newText || existingText.contains(newText)) {
          changed = true;
          return;
        }
        if (newText.startsWith(existingText)) {
          if (element.kind == ConversationElementKind.text) {
            out[i].appendText(newText.substring(existingText.length));
          }
          changed = true;
          return;
        }
        if (element.kind == ConversationElementKind.reasoning &&
            newText.contains(existingText)) {
          changed = true;
          return;
        }
        if (!scanAll) {
          break;
        }
      }
    }
    if (element.text.trim().isNotEmpty &&
        out.isNotEmpty &&
        out.last.kind == element.kind) {
      if (element.kind == ConversationElementKind.reasoning) {
        final existingText = out.last.text.trim();
        final newText = element.text.trim();
        if (existingText != newText &&
            !existingText.contains(newText) &&
            !newText.contains(existingText)) {
          out.last.appendText('\n${element.text}');
        }
        changed = true;
        return;
      }
      if (element.kind == ConversationElementKind.text) {
        out.last.appendText(element.text);
        changed = true;
        return;
      }
    }
    out.add(element);
  }

  void flushTextRun() {
    if (textRun.isEmpty) {
      return;
    }
    final raw = textRun.toString();
    final toolParserParsed = _conversationToolParserElementsForText(
      raw,
      toolCallParser,
    );
    final parserElements = toolParserParsed.changed
        ? toolParserParsed.elements
        : displayMode == ConversationDisplayMode.vllm
            ? _vLLMConversationElementsForText(raw)
            : <ConversationElement>[
                ConversationElement.text(
                    _normaliseAssistantTextForDisplay(raw)),
              ];
    if (toolParserParsed.changed ||
        parserElements.length != 1 ||
        parserElements.single.kind != ConversationElementKind.text ||
        parserElements.single.text != raw) {
      changed = true;
    }
    for (final element in parserElements) {
      addDisplayElement(element);
    }
    textRun.clear();
  }

  for (final element in source) {
    if (element.kind == ConversationElementKind.text) {
      textRun.write(element.text);
    } else {
      flushTextRun();
      addDisplayElement(element);
    }
  }
  flushTextRun();
  if (out.length != source.length) {
    changed = true;
  }
  if (!changed) {
    return List<ConversationElement>.unmodifiable(source);
  }
  return List<ConversationElement>.unmodifiable(out);
}

List<ConversationElement> _fallbackConversationElementsForDisplay(
  ChatMessage message,
) {
  if (message.usesVLLMConversationDisplay) {
    // When the text already starts with a <think> tag, _vLLMConversationElementsForText
    // will extract the reasoning content from it. Skip the explicit reasoningText
    // element to prevent duplicating the same reasoning content.
    final textContainsThinkTag =
        RegExp(r'\u003c\s*think\b', caseSensitive: false)
            .hasMatch(message.text);
    final toolParserParsed = _conversationToolParserElementsForText(
      message.text,
      message.toolCallParser,
    );
    final textElements = toolParserParsed.changed
        ? toolParserParsed.elements
        : _vLLMConversationElementsForText(message.text);
    return List<ConversationElement>.unmodifiable([
      if (message.reasoningText.trim().isNotEmpty && !textContainsThinkTag)
        ConversationElement.reasoning(
          _normaliseVLLMDisplaySegment(message.reasoningText),
        ),
      ...textElements,
      for (final tool in message.tools.values)
        if (_runtimeToolHasDisplayData(tool)) ConversationElement.tool(tool),
      for (final ask in message.asks) ConversationElement.ask(ask),
    ]);
  }
  final toolParserParsed = _conversationToolParserElementsForText(
    message.text,
    message.toolCallParser,
  );
  return List<ConversationElement>.unmodifiable([
    if (message.reasoningText.trim().isNotEmpty)
      ConversationElement.reasoning(message.reasoningText),
    if (toolParserParsed.changed)
      ...toolParserParsed.elements
    else if (message.text.trim().isNotEmpty)
      ConversationElement.text(
        _normaliseAssistantTextForDisplay(message.text),
      ),
    for (final tool in message.tools.values)
      if (_runtimeToolHasDisplayData(tool)) ConversationElement.tool(tool),
    for (final ask in message.asks) ConversationElement.ask(ask),
  ]);
}

class ToolParserDisplayResult {
  const ToolParserDisplayResult({
    required this.elements,
    required this.changed,
  });

  final List<ConversationElement> elements;
  final bool changed;
}

abstract class ConversationToolParserDisplayAdapter {
  const ConversationToolParserDisplayAdapter();

  bool supports(String parserName);

  ToolParserDisplayResult parse(String text);
}

class ConversationToolParserDisplayRegistry {
  const ConversationToolParserDisplayRegistry(this.adapters);

  final List<ConversationToolParserDisplayAdapter> adapters;

  ToolParserDisplayResult parse(String text, String parserName) {
    if (text.isEmpty) {
      return const ToolParserDisplayResult(
        elements: <ConversationElement>[],
        changed: false,
      );
    }
    final adapter =
        adapters.cast<ConversationToolParserDisplayAdapter?>().firstWhere(
              (adapter) => adapter?.supports(parserName) ?? false,
              orElse: () => null,
            );
    if (adapter == null) {
      return ToolParserDisplayResult(
        elements: <ConversationElement>[ConversationElement.text(text)],
        changed: false,
      );
    }
    return adapter.parse(text);
  }
}

const ConversationToolParserDisplayRegistry
    _conversationToolParserDisplayRegistry =
    ConversationToolParserDisplayRegistry(<ConversationToolParserDisplayAdapter>[
  QwenToolParserDisplayAdapter(),
]);

ToolParserDisplayResult _conversationToolParserElementsForText(
  String text,
  String parserName,
) {
  return _conversationToolParserDisplayRegistry.parse(text, parserName);
}

class QwenToolParserDisplayAdapter
    extends ConversationToolParserDisplayAdapter {
  const QwenToolParserDisplayAdapter();

  static final RegExp _blockPattern = RegExp(
    r'🔧TOOL_CALL_START_9f8e7d6c5b4a3210\s*(.*?)\s*🔚TOOL_CALL_END_0123456789abcdef',
    dotAll: true,
  );
  static final RegExp _functionNamePattern = RegExp(
    r'<function_name>\s*([\s\S]*?)\s*</function_name>',
    caseSensitive: false,
  );
  static final RegExp _parametersPattern = RegExp(
    r'<parameters>\s*([\s\S]*?)\s*</parameters>',
    caseSensitive: false,
  );

  @override
  bool supports(String parserName) {
    final normalized = _normaliseToolParserName(parserName);
    return normalized == 'qwen-tool-parser' ||
        normalized == 'qwen-tool' ||
        normalized == 'pi-qwen-tool-parser' ||
        normalized == 'pi-qwen-tool' ||
        normalized == 'qwen-xml-delimiters';
  }

  @override
  ToolParserDisplayResult parse(String text) {
    final elements = <ConversationElement>[];
    var cursor = 0;
    var changed = false;
    var toolIndex = 0;

    void addText(String value) {
      final followsTool = elements.isNotEmpty &&
          elements.last.kind == ConversationElementKind.tool;
      final source =
          followsTool ? value.replaceFirst(RegExp(r'^[\s\r\n]+'), '') : value;
      final clean = _normaliseAssistantTextForDisplay(source);
      if (clean.isEmpty) {
        return;
      }
      final last = elements.isEmpty ? null : elements.last;
      if (last != null && last.kind == ConversationElementKind.text) {
        last.appendText(clean);
      } else {
        elements.add(ConversationElement.text(clean));
      }
    }

    for (final match in _blockPattern.allMatches(text)) {
      changed = true;
      addText(text.substring(cursor, match.start));
      final body = match.group(1) ?? '';
      final name =
          _functionNamePattern.firstMatch(body)?.group(1)?.trim() ?? '';
      if (name.isNotEmpty) {
        final args = _normaliseQwenToolArguments(
          _parametersPattern.firstMatch(body)?.group(1),
        );
        elements.add(ConversationElement.tool(RuntimeTool(
          id: 'display_qwen_tool_${toolIndex++}',
          name: name,
          input: args,
          output: '',
          isError: false,
          running: false,
        )));
      }
      cursor = match.end;
    }
    addText(text.substring(cursor));

    final withoutPartial = _stripPartialQwenToolCall(elements, text);
    if (withoutPartial.changed) {
      changed = true;
      return withoutPartial;
    }
    return ToolParserDisplayResult(
      elements: List<ConversationElement>.unmodifiable(elements),
      changed: changed,
    );
  }

  ToolParserDisplayResult _stripPartialQwenToolCall(
    List<ConversationElement> elements,
    String original,
  ) {
    final start = original.lastIndexOf('🔧TOOL_CALL_START_9f8e7d6c5b4a3210');
    if (start < 0) {
      return ToolParserDisplayResult(
        elements: List<ConversationElement>.unmodifiable(elements),
        changed: false,
      );
    }
    final end = original.indexOf('🔚TOOL_CALL_END_0123456789abcdef', start);
    if (end >= 0) {
      return ToolParserDisplayResult(
        elements: List<ConversationElement>.unmodifiable(elements),
        changed: false,
      );
    }
    final stripped = original.substring(0, start);
    final parsed = parse(stripped);
    return ToolParserDisplayResult(elements: parsed.elements, changed: true);
  }
}

String _normaliseToolParserName(String value) {
  return value.trim().toLowerCase().replaceAll('_', '-');
}

String _normaliseQwenToolArguments(String? raw) {
  final value = raw?.trim() ?? '';
  if (value.isEmpty) {
    return '{}';
  }
  try {
    final decoded = jsonDecode(value);
    return jsonEncode(decoded);
  } catch (_) {
    // Match github.com/cmcconomy/pi-qwen-tool-parser's forgiving behavior:
    // malformed <parameters> content should not prevent displaying the tool
    // call, but the arguments fall back to an empty JSON object.
    return '{}';
  }
}

class _VLLMTextSegment {
  const _VLLMTextSegment(this.kind, this.text);

  final ConversationElementKind kind;
  final String text;
}

List<ConversationElement> _vLLMConversationElementsForText(String raw) {
  if (raw.isEmpty) {
    return const [];
  }
  final elements = <ConversationElement>[];
  void addElement(ConversationElementKind kind, String text) {
    final clean = _normaliseVLLMDisplaySegment(text);
    if (clean.isEmpty) {
      return;
    }
    final last = elements.isEmpty ? null : elements.last;
    if (last != null && last.kind == kind) {
      last.appendText(clean);
      return;
    }
    if (kind == ConversationElementKind.reasoning) {
      elements.add(ConversationElement.reasoning(clean));
    } else {
      elements.add(ConversationElement.text(clean));
    }
  }

  for (final segment in _splitVLLMThinkSegments(raw)) {
    if (segment.kind == ConversationElementKind.reasoning) {
      addElement(segment.kind, segment.text);
      continue;
    }
    for (final element in _vLLMToolCallElementsForText(segment.text)) {
      if (element.kind == ConversationElementKind.text) {
        addElement(ConversationElementKind.text, element.text);
      } else {
        elements.add(element);
      }
    }
  }
  return elements;
}

List<ConversationElement> _vLLMToolCallElementsForText(String raw) {
  if (raw.isEmpty) {
    return const [];
  }
  final elements = <ConversationElement>[];
  var cursor = 0;
  var toolIndex = 0;

  void addText(String value) {
    if (value.isEmpty) {
      return;
    }
    final last = elements.isEmpty ? null : elements.last;
    if (last != null && last.kind == ConversationElementKind.text) {
      last.appendText(value);
    } else {
      elements.add(ConversationElement.text(value));
    }
  }

  void addTool(RuntimeTool tool) {
    elements.add(ConversationElement.tool(
      tool.copyWith(
        id: tool.id.trim().isNotEmpty
            ? tool.id
            : 'display_vllm_tool_${toolIndex++}',
      ),
    ));
  }

  final blockPattern = RegExp(
    r'''<\s*tool_calls?\b[^>]*>[\s\S]*?<\s*/\s*tool_calls?\s*>|<\s*function\s*=\s*["']?[^>"']+["']?\s*>[\s\S]*?<\s*/\s*function(?:\s*=\s*[^>]*)?\s*>''',
    caseSensitive: false,
  );

  for (final match in blockPattern.allMatches(raw)) {
    addText(raw.substring(cursor, match.start));
    final block = match.group(0) ?? '';
    final tools = _runtimeToolsFromVLLMToolCallBlock(block);
    if (tools.isEmpty) {
      addText(block);
    } else {
      for (final tool in tools) {
        addTool(tool);
      }
    }
    cursor = match.end;
  }
  addText(raw.substring(cursor));
  return List<ConversationElement>.unmodifiable(elements);
}

List<RuntimeTool> _runtimeToolsFromVLLMToolCallBlock(String block) {
  final tools = <RuntimeTool>[];

  RuntimeTool? toolFromJson(dynamic decoded) {
    final map = _jsonMap(decoded);
    if (map.isEmpty) {
      return null;
    }
    final function = _jsonMap(map['function']);
    final source = function.isNotEmpty ? function : map;
    final name = firstNonEmpty([
      _string(source['name']),
      _string(source['tool_name'] ?? source['toolName']),
    ]);
    if (name.isEmpty) {
      return null;
    }
    final rawArguments = source.containsKey('arguments')
        ? source['arguments']
        : source.containsKey('parameters')
            ? source['parameters']
            : source['input'];
    final input = rawArguments is String
        ? _normaliseVLLMToolArguments(rawArguments)
        : jsonEncode(rawArguments ?? const <String, dynamic>{});
    return RuntimeTool(
      id: _string(map['id']),
      name: name,
      input: input,
      output: '',
      isError: false,
      running: false,
    );
  }

  final body = block
      .replaceFirst(
          RegExp(r'^\s*<\s*tool_calls?\b[^>]*>\s*', caseSensitive: false), '')
      .replaceFirst(
          RegExp(r'\s*<\s*/\s*tool_calls?\s*>\s*$', caseSensitive: false), '')
      .trim();

  if (body.startsWith('{') || body.startsWith('[')) {
    try {
      final decoded = jsonDecode(body);
      if (decoded is List) {
        for (final item in decoded) {
          final tool = toolFromJson(item);
          if (tool != null) {
            tools.add(tool);
          }
        }
      } else {
        final tool = toolFromJson(decoded);
        if (tool != null) {
          tools.add(tool);
        }
      }
    } catch (_) {
      // Fall through to XML parsing below; some vLLM wrappers contain XML.
    }
  }

  final functionPattern = RegExp(
    r'''<\s*function\s*=\s*["']?([^>"']+)["']?\s*>([\s\S]*?)<\s*/\s*function(?:\s*=\s*[^>]*)?\s*>''',
    caseSensitive: false,
  );
  for (final match in functionPattern.allMatches(body)) {
    final name = (match.group(1) ?? '').trim();
    if (name.isEmpty) {
      continue;
    }
    final params = <String, dynamic>{};
    final functionBody = match.group(2) ?? '';
    final parameterPattern = RegExp(
      r'''<\s*parameter\s*=\s*["']?([^>"']+)["']?\s*>([\s\S]*?)<\s*/\s*parameter(?:\s*=\s*[^>]*)?\s*>''',
      caseSensitive: false,
    );
    for (final param in parameterPattern.allMatches(functionBody)) {
      final key = (param.group(1) ?? '').trim();
      if (key.isEmpty) {
        continue;
      }
      params[key] = _decodeHtmlEntities((param.group(2) ?? '').trim());
    }
    tools.add(RuntimeTool(
      id: '',
      name: name,
      input: jsonEncode(params),
      output: '',
      isError: false,
      running: false,
    ));
  }

  return List<RuntimeTool>.unmodifiable(tools);
}

String _normaliseVLLMToolArguments(String raw) {
  final value = raw.trim();
  if (value.isEmpty) {
    return '{}';
  }
  try {
    return jsonEncode(jsonDecode(value));
  } catch (_) {
    return value;
  }
}

String _decodeHtmlEntities(String value) {
  return value
      .replaceAll('&quot;', '"')
      .replaceAll('&#34;', '"')
      .replaceAll('&apos;', "'")
      .replaceAll('&#39;', "'")
      .replaceAll('&lt;', '<')
      .replaceAll('&gt;', '>')
      .replaceAll('&amp;', '&');
}

String _normaliseVLLMDisplaySegment(String text) {
  final clean = _normaliseAssistantTextForDisplay(
    _stripDanglingVLLMThinkFragments(text),
  );
  var display = clean.replaceFirst(RegExp(r'^\s+'), '');
  // Also strip trailing blank lines to prevent empty visual gaps between
  // text segments and subsequent tool/activity elements.
  while (display.isNotEmpty && RegExp(r'[\r\n]\s*$').hasMatch(display)) {
    display = display.replaceAll(RegExp(r'[\r\n]+\s*$'), '');
  }
  return display;
}

List<_VLLMTextSegment> _splitVLLMThinkSegments(String raw) {
  final tagPattern = RegExp(r'<\s*(/?)\s*think\s*>', caseSensitive: false);
  final out = <_VLLMTextSegment>[];
  var cursor = 0;
  var inThink = false;

  void addSegment(int start, int end) {
    if (end <= start) {
      return;
    }
    out.add(_VLLMTextSegment(
      inThink
          ? ConversationElementKind.reasoning
          : ConversationElementKind.text,
      raw.substring(start, end),
    ));
  }

  for (final match in tagPattern.allMatches(raw)) {
    addSegment(cursor, match.start);
    final isClose = (match.group(1) ?? '').isNotEmpty;
    inThink = !isClose;
    cursor = match.end;
  }
  addSegment(cursor, raw.length);
  return out;
}

String _stripDanglingVLLMThinkFragments(String text) {
  return text
      .replaceAll(
        RegExp(r'<\s*/?\s*t(?:h(?:i(?:n(?:k)?)?)?)?\s*$', caseSensitive: false),
        '',
      )
      .replaceAll(
        RegExp(r'<\s*/\s*think\s*>', caseSensitive: false),
        '',
      );
}

String lmStudioRepeatedAssistantTextKey(String text) {
  final compact = text.trim().replaceAll(RegExp(r'\s+'), ' ');
  if (compact.length < 24) {
    return '';
  }
  return compact.toLowerCase();
}

bool conversationElementHasActionAfter(
  List<ConversationElement> elements,
  int index,
) {
  for (var i = index + 1; i < elements.length; i++) {
    final element = elements[i];
    if (element.kind == ConversationElementKind.tool && element.tool != null) {
      return true;
    }
    if (element.kind == ConversationElementKind.ask && element.ask != null) {
      return true;
    }
  }
  return false;
}

List<String> visibleLMStudioAssistantTextBlocks(
  List<ConversationElement> elements,
) {
  final seenTextBlocks = <String>[];
  final visible = <String>[];
  for (final element in elements) {
    if (element.kind != ConversationElementKind.text) {
      continue;
    }
    final text = element.text;
    if (text.trim().isEmpty) {
      continue;
    }
    final deduped = dedupeLMStudioRepeatedAssistantText(text, seenTextBlocks);
    rememberLMStudioRepeatedAssistantText(text, seenTextBlocks);
    if (deduped.trim().isEmpty) {
      continue;
    }
    visible.add(deduped);
  }
  return visible;
}

List<String> lmStudioAssistantTextDedupeBlocks(
  List<ConversationElement> elements,
) {
  final blocks = <String>[];
  for (final element in elements) {
    if (element.kind != ConversationElementKind.text) {
      continue;
    }
    rememberLMStudioRepeatedAssistantText(element.text, blocks);
  }
  return blocks;
}

void rememberLMStudioRepeatedAssistantText(
  String text,
  List<String> previousTextBlocks,
) {
  final trimmed = text.trim();
  if (lmStudioRepeatedAssistantTextKey(trimmed).isEmpty) {
    return;
  }
  previousTextBlocks.add(trimmed);
  for (final part in trimmed.split(RegExp(r'\n\s*\n+'))) {
    final normalized = part.trim();
    if (lmStudioRepeatedAssistantTextKey(normalized).isEmpty) {
      continue;
    }
    if (lmStudioRepeatedAssistantTextKey(normalized) ==
        lmStudioRepeatedAssistantTextKey(trimmed)) {
      continue;
    }
    previousTextBlocks.add(normalized);
  }
}

String dedupeLMStudioRepeatedAssistantText(
  String text,
  List<String> previousTextBlocks,
) {
  var value = text;
  for (final previous in previousTextBlocks) {
    value = _stripLMStudioRepeatedTextPrefix(value, previous);
    if (value.trim().isEmpty) {
      return '';
    }
  }
  value = _collapseLMStudioRepeatedParagraphs(value);
  final key = lmStudioRepeatedAssistantTextKey(value);
  if (key.isEmpty) {
    return value;
  }
  for (final previous in previousTextBlocks) {
    if (lmStudioRepeatedAssistantTextKey(previous) == key) {
      return '';
    }
  }
  return value;
}

String _collapseLMStudioRepeatedParagraphs(String text) {
  final parts = text
      .trim()
      .split(RegExp(r'\n\s*\n+'))
      .map((part) => part.trim())
      .where((part) => part.isNotEmpty)
      .toList();
  if (parts.length < 2) {
    return text;
  }
  final collapsed = <String>[];
  var lastKey = '';
  for (final part in parts) {
    final key = lmStudioRepeatedAssistantTextKey(part);
    if (key.isNotEmpty && key == lastKey) {
      continue;
    }
    collapsed.add(part);
    lastKey = key;
  }
  return collapsed.join('\n\n');
}

bool shouldInsertFinalAssistantOutput(
  ChatMessage assistant,
  String finalOutput,
) {
  return finalAssistantOutputToInsert(assistant, finalOutput).trim().isNotEmpty;
}

String finalAssistantOutputToInsert(
  ChatMessage assistant,
  String finalOutput,
) {
  final output = finalOutput.trim();
  if (output.isEmpty) {
    return '';
  }
  final existing = assistant.text.trim();
  if (existing.isEmpty) {
    return output;
  }
  if (existing == output) {
    return '';
  }
  if (assistant.usesVLLMConversationDisplay) {
    return _finalOutputDeltaForStreamedAssistantText(
      _vLLMTextForFinalOutputDedupe(existing),
      _vLLMTextForFinalOutputDedupe(output),
    ).trimLeft();
  }
  if (!assistant.usesLMStudioConversationDisplay) {
    final normalizedExisting =
        _normaliseAssistantTextForDisplay(existing).trim();
    final normalizedOutput = _normaliseAssistantTextForDisplay(output).trim();
    if (normalizedOutput.isEmpty || normalizedOutput == normalizedExisting) {
      return '';
    }
    final visibleExisting = _normalisedAssistantVisibleText(assistant);
    if (visibleExisting.isNotEmpty) {
      final visibleDelta = _finalOutputDeltaForStreamedAssistantText(
        visibleExisting,
        normalizedOutput,
      );
      if (visibleDelta.trim().isEmpty) {
        return '';
      }
      if (visibleDelta != normalizedOutput) {
        return visibleDelta;
      }
    }
    final normalizedDelta = _finalOutputDeltaForStreamedAssistantText(
      normalizedExisting,
      normalizedOutput,
    );
    if (normalizedDelta.trim().isEmpty) {
      return '';
    }
    if (normalizedDelta != normalizedOutput) {
      if (output.startsWith(existing)) {
        return output.substring(existing.length);
      }
      return normalizedDelta;
    }
    return '';
  }
  if (output.startsWith(existing)) {
    final suffix = output.substring(existing.length);
    final dedupedSuffix = dedupeLMStudioRepeatedAssistantText(
      suffix,
      lmStudioAssistantTextDedupeBlocks(assistant.displayElements),
    ).trim();
    if (dedupedSuffix.isEmpty) {
      return '';
    }
    final suffixCompareKey = _lmStudioAssistantTextCompareKey(dedupedSuffix);
    final visibleBlocks =
        visibleLMStudioAssistantTextBlocks(assistant.displayElements);
    if (visibleBlocks.any(
      (block) => _lmStudioAssistantTextCompareKey(block) == suffixCompareKey,
    )) {
      return '';
    }
    return dedupedSuffix;
  }
  if (!assistant.usesLMStudioConversationDisplay) {
    return '';
  }
  final outputCompareKey = _lmStudioAssistantTextCompareKey(output);
  final visibleBlocks =
      visibleLMStudioAssistantTextBlocks(assistant.displayElements);
  if (visibleBlocks.any(
      (block) => _lmStudioAssistantTextCompareKey(block) == outputCompareKey)) {
    return '';
  }
  final deduped = dedupeLMStudioRepeatedAssistantText(
    output,
    lmStudioAssistantTextDedupeBlocks(assistant.displayElements),
  );
  return deduped.trim();
}

String _finalOutputDeltaForStreamedAssistantText(
  String existingText,
  String finalOutput,
) {
  final normalizedExisting =
      _normaliseAssistantTextForDisplay(existingText).trim();
  final normalizedOutput =
      _normaliseAssistantTextForDisplay(finalOutput).trim();
  if (normalizedOutput.isEmpty || normalizedExisting == normalizedOutput) {
    return '';
  }
  if (normalizedExisting.isEmpty) {
    return normalizedOutput;
  }

  final compactExisting = _assistantTextDedupeKey(normalizedExisting);
  final compactOutput = _assistantTextDedupeKey(normalizedOutput);
  if (compactOutput.isEmpty || compactOutput == compactExisting) {
    return '';
  }

  if (normalizedOutput.startsWith(normalizedExisting)) {
    return normalizedOutput.substring(normalizedExisting.length);
  }
  if (compactOutput.startsWith(compactExisting)) {
    final overlap = _longestWhitespaceInsensitivePrefixOverlap(
      normalizedExisting,
      normalizedOutput,
    );
    if (overlap >= 0 && overlap < normalizedOutput.length) {
      return normalizedOutput.substring(overlap);
    }
    return '';
  }

  // Some OpenAI-compatible/vLLM runtimes send the full assistant output again
  // in the terminal result after all token deltas have already been streamed.
  // Avoid appending that payload when the visible text is already present in
  // the active assistant message, even if display/tool-call normalization or
  // whitespace chunking means the raw strings are not byte-for-byte equal.
  if (compactExisting.endsWith(compactOutput) ||
      compactExisting.contains(compactOutput)) {
    return '';
  }
  return normalizedOutput;
}

String _vLLMTextForFinalOutputDedupe(String value) {
  return _vLLMConversationElementsForText(value)
      .where((element) => element.kind == ConversationElementKind.text)
      .map((element) => element.text.trim())
      .where((text) => text.isNotEmpty)
      .join('\n')
      .trim();
}

String _assistantTextDedupeKey(String value) {
  return _normaliseAssistantTextForDisplay(value)
      .replaceAll(RegExp(r'\s+'), ' ')
      .trim();
}

int _longestWhitespaceInsensitivePrefixOverlap(
  String existingText,
  String finalOutput,
) {
  var existingIndex = 0;
  var outputIndex = 0;
  var lastOutputIndex = -1;

  bool isWhitespace(String char) => char.trim().isEmpty;

  while (
      existingIndex < existingText.length && outputIndex < finalOutput.length) {
    final existingChar = existingText[existingIndex];
    final outputChar = finalOutput[outputIndex];
    if (isWhitespace(existingChar) && isWhitespace(outputChar)) {
      while (existingIndex < existingText.length &&
          isWhitespace(existingText[existingIndex])) {
        existingIndex++;
      }
      while (outputIndex < finalOutput.length &&
          isWhitespace(finalOutput[outputIndex])) {
        outputIndex++;
      }
      lastOutputIndex = outputIndex;
      continue;
    }
    if (existingChar != outputChar) {
      return -1;
    }
    existingIndex++;
    outputIndex++;
    lastOutputIndex = outputIndex;
  }

  while (existingIndex < existingText.length &&
      isWhitespace(existingText[existingIndex])) {
    existingIndex++;
  }
  return existingIndex == existingText.length ? lastOutputIndex : -1;
}

String _normalisedAssistantVisibleText(ChatMessage assistant) {
  final visible = assistant.displayElements
      .where((element) => element.kind == ConversationElementKind.text)
      .map((element) => _normaliseAssistantTextForDisplay(element.text).trim())
      .where((text) => text.isNotEmpty)
      .join('\n');
  return visible.trim();
}

String _stripLMStudioRepeatedTextPrefix(String text, String previous) {
  final previousTrimmed = previous.trim();
  if (lmStudioRepeatedAssistantTextKey(previousTrimmed).isEmpty) {
    return text;
  }
  var value = text;
  while (true) {
    final leftTrimmed = value.trimLeft();
    if (!leftTrimmed.startsWith(previousTrimmed)) {
      return value;
    }
    final leadingLength = value.length - leftTrimmed.length;
    final tail = leftTrimmed.substring(previousTrimmed.length).trimLeft();
    if (tail.isEmpty) {
      return '';
    }
    value = '${value.substring(0, leadingLength)}$tail';
  }
}

String _lmStudioAssistantTextCompareKey(String text) {
  return text.trim().replaceAll(RegExp(r'\s+'), ' ').toLowerCase();
}

enum ChatAttachmentType { file, image, plugin }

class ChatAttachment {
  ChatAttachment({
    required this.path,
    required this.name,
    required this.isImage,
    this.temporary = false,
    this.previewPath = '',
    ChatAttachmentType? type,
    this.pluginId = '',
    this.version = '',
    this.pluginKind = '',
    this.description = '',
    this.icon = '',
    this.enabled = true,
  }) : type = type ??
            (isImage ? ChatAttachmentType.image : ChatAttachmentType.file);

  factory ChatAttachment.fromPath(String path) {
    final cleanPath = path.trim();
    return ChatAttachment(
      path: cleanPath,
      name: _basename(cleanPath),
      isImage: isImageAttachmentPath(cleanPath),
    );
  }

  factory ChatAttachment.plugin(PluginSummaryItem plugin) {
    final id = plugin.id.trim();
    final name = plugin.name.trim();
    return ChatAttachment(
      path: '',
      name: firstNonEmpty([name, id, 'Plugin']),
      isImage: false,
      type: ChatAttachmentType.plugin,
      pluginId: id,
      version: plugin.version.trim(),
      pluginKind: plugin.kind.trim(),
      description: plugin.description.trim(),
      enabled: plugin.enabled,
    );
  }

  factory ChatAttachment.fromJson(Map<String, dynamic> json) {
    final rawType = _string(json['type'] ?? json['kind']).trim().toLowerCase();
    if (rawType == 'plugin' ||
        json.containsKey('id') ||
        json.containsKey('pluginId')) {
      final pluginId = _string(json['pluginId'] ?? json['id']).trim();
      final name = _string(json['name']).trim();
      return ChatAttachment(
        path: '',
        name: firstNonEmpty([name, pluginId, 'Plugin']),
        isImage: false,
        type: ChatAttachmentType.plugin,
        pluginId: pluginId,
        version: _string(json['version']).trim(),
        pluginKind: _string(json['pluginKind'] ?? json['kind']).trim(),
        description: _string(json['description']).trim(),
        icon: _string(json['icon']).trim(),
        enabled: json.containsKey('enabled') ? _bool(json['enabled']) : true,
      );
    }
    final path = _string(json['path']).trim();
    final previewPath = _string(
      json['previewPath'] ?? json['preview_path'] ?? json['sourcePath'],
    ).trim();
    final image = rawType == 'image' ||
        _bool(json['isImage']) ||
        isImageAttachmentPath(path) ||
        isImageAttachmentPath(previewPath);
    return ChatAttachment(
      path: path,
      name: _string(json['name'], fallback: _basename(path)).trim(),
      isImage: image,
      temporary: _bool(json['temporary']),
      previewPath: previewPath,
      type: image ? ChatAttachmentType.image : ChatAttachmentType.file,
    );
  }

  final String path;
  final String name;
  final bool isImage;
  final bool temporary;
  final String previewPath;
  final ChatAttachmentType type;
  final String pluginId;
  final String version;
  final String pluginKind;
  final String description;
  final String icon;
  final bool enabled;

  String get kind => isPlugin ? 'plugin' : (isImage ? 'image' : 'file');

  bool get isPlugin => type == ChatAttachmentType.plugin;

  String get displayName => isPlugin
      ? firstNonEmpty([name.trim(), pluginId.trim(), 'Plugin'])
      : firstNonEmpty(
          [name.trim(), _basename(path), path.trim(), 'Attachment']);

  String get stableKey => isPlugin
      ? 'plugin:${firstNonEmpty([pluginId.trim(), name.trim()])}'
      : '$kind:${path.trim().isEmpty ? name.trim() : path.trim()}';

  Map<String, dynamic> toJson() {
    if (isPlugin) {
      return {
        'type': 'plugin',
        if (pluginId.trim().isNotEmpty) 'id': pluginId.trim(),
        'name': displayName,
        if (version.trim().isNotEmpty) 'version': version.trim(),
        if (pluginKind.trim().isNotEmpty) 'kind': pluginKind.trim(),
        if (description.trim().isNotEmpty) 'description': description.trim(),
        if (icon.trim().isNotEmpty) 'icon': icon.trim(),
        'enabled': enabled,
      };
    }
    return {
      'type': kind,
      'path': path,
      'name': displayName,
      'isImage': isImage,
      if (temporary) 'temporary': true,
    };
  }
}

class QueuedChatInput {
  QueuedChatInput({
    required this.id,
    required this.input,
    required this.displayText,
    required this.attachments,
    this.turnEconomyMode = tcTurnEconomyModeOff,
    this.turnMode = '',
    this.steerPrompt = '',
    this.modelRoute = ChatModelRoute.empty,
    this.thinkingMode = ChatThinkingMode.general,
  });

  final int id;
  final String input;
  final String displayText;
  final List<ChatAttachment> attachments;
  final String turnEconomyMode;
  final String turnMode;
  final String steerPrompt;
  final ChatModelRoute modelRoute;
  final ChatThinkingMode thinkingMode;

  String get preview {
    if (displayText.trim().isNotEmpty) {
      return previewText(displayText, max: 140);
    }
    if (attachments.isNotEmpty) {
      final pluginCount = attachments.where((item) => item.isPlugin).length;
      final imageCount =
          attachments.where((item) => !item.isPlugin && item.isImage).length;
      final fileCount =
          attachments.where((item) => !item.isPlugin && !item.isImage).length;
      final parts = <String>[
        if (pluginCount > 0) _countLabel(pluginCount, 'plugin', 'plugins'),
        if (imageCount > 0) _countLabel(imageCount, 'image', 'images'),
        if (fileCount > 0) _countLabel(fileCount, 'file', 'files'),
      ];
      return parts.isEmpty ? 'Attachments' : parts.join(', ');
    }
    final text = input;
    return previewText(text, max: 140);
  }
}

String visibleQueuedInputText(QueuedChatInput queued) {
  final displayText = chatEndUserDisplayText(queued.displayText);
  if (displayText.isNotEmpty) {
    return displayText;
  }
  return queued.attachments.isEmpty ? chatEndUserDisplayText(queued.input) : '';
}

RuntimeWorkforce? trackedWorkforceForChat(ChatConversation chat) {
  final activeWorkforce = chat.activeAssistant?.workforce;
  if (activeWorkforce != null && !activeWorkforce.isEmpty) {
    return activeWorkforce;
  }
  for (final message in chat.messages.reversed) {
    final workforce = message.workforce;
    if (workforce != null && !workforce.isEmpty) {
      return workforce;
    }
  }
  return null;
}

ChatMessage? trackedWorkforceMessageForChat(ChatConversation chat) {
  final activeAssistant = chat.activeAssistant;
  final activeWorkforce = activeAssistant?.workforce;
  if (activeAssistant != null &&
      activeWorkforce != null &&
      !activeWorkforce.isEmpty) {
    return activeAssistant;
  }
  for (final message in chat.messages.reversed) {
    final workforce = message.workforce;
    if (workforce != null && !workforce.isEmpty) {
      return message;
    }
  }
  return null;
}

bool chatHasWorkforceTracking(ChatConversation chat) {
  return trackedWorkforceForChat(chat) != null;
}

bool shouldApplyWorkforceUpdateToChat({
  required ChatConversation chat,
  required RuntimeWorkforce workforce,
}) {
  if (workforce.isEmpty) {
    return false;
  }
  return chat.busy || chatHasWorkforceTracking(chat);
}

RuntimeWorkforce scopedWorkforceForChatUpdate({
  required ChatConversation chat,
  required RuntimeWorkforce workforce,
}) {
  final tracked = trackedWorkforceForChat(chat);
  if (tracked == null ||
      tracked.isEmpty ||
      workforce.isEmpty ||
      isDirectWorkforceEvent(workforce)) {
    return workforce;
  }
  final scoped =
      workforce.filterToTracked(tracked).mergeMissingTrackedAgents(tracked);
  final replacement = workforce.activeReplacementForFailedTracked(tracked);
  if (!replacement.isEmpty &&
      (scoped.isEmpty || !scoped.hasActiveAgents && scoped.hasFailedState)) {
    return replacement;
  }
  return scoped;
}

bool isDirectWorkforceEvent(RuntimeWorkforce workforce) {
  switch (workforce.source.trim().toLowerCase()) {
    case 'team_create':
    case 'team_get':
    case 'autonomous':
    case 'automation':
    case 'agent':
      return !workforce.isEmpty;
    default:
      return false;
  }
}

bool shouldApplyStreamedWorkforceToChat({
  required ChatConversation chat,
  required RuntimeWorkforce workforce,
}) {
  if (workforce.isEmpty) {
    return false;
  }
  return chat.busy ||
      chatHasWorkforceTracking(chat) ||
      isDirectWorkforceEvent(workforce);
}

bool isUnknownAutoByTasteCommandOutput({
  required String activeInput,
  required String output,
}) {
  if (!isAutoByTastelashPrompt(activeInput)) {
    return false;
  }
  final normalized = output.trim().toLowerCase();
  return normalized == 'unknown command: /AutoByTaste' ||
      normalized == 'unknown command: /AutoByTaste' ||
      normalized.contains('unknown command /AutoByTaste') ||
      normalized.contains('unknown command /AutoByTaste');
}

String AutoByTasteBackendCompatibilityMessage() {
  return 'AutoByTaste mode needs a newer TasteCode runtime with the bundled '
      'AutoByTaste plugin enabled. Restart the TasteCode runtime from this '
      'workspace, then try AutoByTaste mode again.';
}

String composePromptWithAttachments(
  String text,
  List<ChatAttachment> attachments,
) {
  final buffer = StringBuffer();
  final trimmed = text.trim();
  if (trimmed.isNotEmpty) {
    buffer.writeln(trimmed);
  }
  final fileAttachments =
      attachments.where((attachment) => !attachment.isPlugin).toList();
  if (fileAttachments.isNotEmpty) {
    if (buffer.isNotEmpty) {
      buffer.writeln();
    }
    buffer.writeln('Attached files:');
    for (final attachment in fileAttachments) {
      buffer.writeln(
        '- uploaded ${attachment.kind} "${attachment.name}": ${attachment.path}',
      );
    }
    buffer.writeln();
    buffer.write(
      'Use only these temporary uploaded file paths for this request. '
      'Do not access or infer the original source file paths. '
      'Inspect uploaded image paths when visual context is needed.',
    );
  }
  return buffer.toString().trimRight();
}

bool shouldRequestPronunciationMcpRecording(
  String input,
  List<ChatAttachment> attachments,
) {
  final normalized = input.toLowerCase();
  return attachments.isEmpty &&
      normalized.contains('pronunciation-mcp') &&
      !normalized.contains('@pronunciation-mcp');
}

String pronunciationMcpPromptForRecording(
  String originalPrompt, {
  required String audioPath,
}) {
  final expected = expectedTextForPronunciationPrompt(originalPrompt);
  final buffer = StringBuffer()
    ..writeln('Use the pronunciation-mcp MCP server now.')
    ..writeln('Call pronunciation_check with:')
    ..writeln('- audio_path: $audioPath')
    ..writeln('- content_type: ${audioContentTypeForPath(audioPath)}');
  if (expected.isNotEmpty) {
    buffer.writeln('- expected_text: $expected');
  } else {
    buffer.writeln(
      '- expected_text: infer the intended phrase from the user request if it is explicit; otherwise omit it and return model-only feedback.',
    );
  }
  buffer
    ..writeln()
    ..writeln(
        'After the tool call, explain the score, recognized text, missing/incorrect words, and recommendations in the chat.')
    ..writeln()
    ..writeln('Original user request:')
    ..write(originalPrompt.trim());
  return buffer.toString().trimRight();
}

String expectedTextForPronunciationPrompt(String prompt) {
  var text = prompt.trim();
  text = text.replaceAll(
      RegExp(r'@?pronunciation-mcp', caseSensitive: false), ' ');
  final quoted = RegExp(r'''["“”']([^"“”']{2,})["“”']''').firstMatch(text);
  if (quoted != null) {
    return quoted.group(1)?.trim() ?? '';
  }
  final phraseMatch = RegExp(
    r'(?:phrase|sentence|text|saying|say|pronounce)\s*[:=-]\s*(.+)$',
    caseSensitive: false,
  ).firstMatch(text);
  if (phraseMatch != null) {
    return phraseMatch.group(1)?.trim() ?? '';
  }
  return text
      .replaceAll(
        RegExp(
          r'\b(check|test|analy[sz]e|my|pronunciation|voice|recording|please|with|using|use|for)\b',
          caseSensitive: false,
        ),
        ' ',
      )
      .replaceAll(RegExp(r'\s+'), ' ')
      .trim();
}

String audioContentTypeForPath(String path) {
  final lower = _stripPathQueryFragment(path).toLowerCase();
  if (lower.endsWith('.wav')) return 'audio/wav';
  if (lower.endsWith('.webm')) return 'audio/webm';
  if (lower.endsWith('.m4a')) return 'audio/mp4';
  if (lower.endsWith('.mp3')) return 'audio/mpeg';
  if (lower.endsWith('.flac')) return 'audio/flac';
  if (lower.endsWith('.aiff') || lower.endsWith('.aif')) return 'audio/aiff';
  if (lower.endsWith('.ogg') || lower.endsWith('.opus')) return 'audio/ogg';
  return 'application/octet-stream';
}

Future<ChatAttachment> createTemporaryChatAttachmentFromXFile(
  XFile source, {
  required String uploadRoot,
}) async {
  final root = io.Directory(uploadRoot.trim());
  await root.create(recursive: true);
  final originalName = firstNonEmpty([
    source.name.trim(),
    _basename(source.path),
    'recording.webm',
  ]);
  final safeName = sanitizeUploadFileName(originalName);
  final uploadPath = await uniqueUploadFilePath(root.path, safeName);
  final copied = io.File(uploadPath);
  await copied.writeAsBytes(await source.readAsBytes(), flush: true);
  return ChatAttachment(
    path: copied.path,
    name: originalName,
    isImage: isImageAttachmentPath(originalName) ||
        isImageAttachmentPath(source.path),
    temporary: true,
    previewPath: source.path,
  );
}

Future<ChatAttachment> createTemporaryChatAttachmentFromPath(
  String sourcePath, {
  required String uploadRoot,
}) async {
  final source = io.File(sourcePath.trim());
  if (!await source.exists()) {
    throw io.FileSystemException('file does not exist', source.path);
  }
  final root = io.Directory(uploadRoot.trim());
  await root.create(recursive: true);
  final originalName = _basename(source.path);
  final safeName = sanitizeUploadFileName(originalName);
  final uploadPath = await uniqueUploadFilePath(root.path, safeName);
  final copied = await source.copy(uploadPath);
  return ChatAttachment(
    path: copied.path,
    name: originalName.trim().isEmpty ? safeName : originalName,
    isImage: isImageAttachmentPath(originalName),
    temporary: true,
    previewPath: source.path,
  );
}

Future<String> uniqueUploadFilePath(String uploadRoot, String fileName) async {
  final safeName = sanitizeUploadFileName(fileName);
  final ext = RegExp(r'\.[^.]*$').firstMatch(safeName)?.group(0) ?? '';
  final stem = ext.isEmpty
      ? safeName
      : safeName.substring(0, safeName.length - ext.length);
  var index = 0;
  while (true) {
    final name = index == 0 ? safeName : '$stem-$index$ext';
    final path = joinWorkspacePath(uploadRoot, [name]);
    if (!await io.File(path).exists()) {
      return path;
    }
    index++;
  }
}

String sanitizeUploadFileName(String name) {
  final base = _basename(name.trim())
      .replaceAll(RegExp(r'[\x00-\x1f\x7f/\\:*?"<>|]+'), '_')
      .replaceAll(RegExp(r'\s+'), ' ')
      .trim();
  if (base.isEmpty || base == '.' || base == '..') {
    return 'upload';
  }
  return base.length > 120 ? base.substring(base.length - 120) : base;
}

Future<void> deleteTemporaryChatAttachments(
  Iterable<ChatAttachment> attachments,
) async {
  for (final attachment in attachments) {
    if (!attachment.temporary) {
      continue;
    }
    try {
      final file = io.File(attachment.path);
      if (await file.exists()) {
        await file.delete();
      }
    } catch (_) {
      // Temporary upload cleanup should never disrupt chat state.
    }
  }
}

List<ChatAttachment> chatTemporaryAttachments(ChatConversation chat) {
  return [
    for (final message in chat.messages) ...message.attachments,
    for (final queued in chat.queuedInputs) ...queued.attachments,
  ].where((attachment) => attachment.temporary).toList(growable: false);
}

Future<void> deleteTemporaryChatAttachmentsForChat(ChatConversation chat) {
  return deleteTemporaryChatAttachments(chatTemporaryAttachments(chat));
}

bool isImageAttachmentPath(String path) {
  final lower = _stripPathQueryFragment(path).toLowerCase();
  return lower.endsWith('.png') ||
      lower.endsWith('.jpg') ||
      lower.endsWith('.jpeg') ||
      lower.endsWith('.gif') ||
      lower.endsWith('.webp') ||
      lower.endsWith('.bmp') ||
      lower.endsWith('.heic') ||
      lower.endsWith('.heif') ||
      lower.endsWith('.tif') ||
      lower.endsWith('.tiff');
}

bool isVideoAttachmentPath(String path) {
  final lower = _stripPathQueryFragment(path).toLowerCase();
  return lower.endsWith('.mp4') ||
      lower.endsWith('.mov') ||
      lower.endsWith('.m4v') ||
      lower.endsWith('.webm') ||
      lower.endsWith('.avi') ||
      lower.endsWith('.mkv') ||
      lower.endsWith('.ogv') ||
      lower.endsWith('.3gp') ||
      lower.endsWith('.3g2');
}

String _stripPathQueryFragment(String path) {
  final value = path.trim();
  final queryIndex = value.indexOf('?');
  final fragmentIndex = value.indexOf('#');
  final indexes = [
    if (queryIndex >= 0) queryIndex,
    if (fragmentIndex >= 0) fragmentIndex,
  ];
  if (indexes.isEmpty) {
    return value;
  }
  indexes.sort();
  return value.substring(0, indexes.first);
}

String firstNonEmpty(Iterable<String> values) {
  for (final value in values) {
    final trimmed = value.trim();
    if (trimmed.isNotEmpty) {
      return trimmed;
    }
  }
  return '';
}

String composerGitBranchLabel(RuntimeGitStatus? status) {
  if (status == null) {
    return 'no git';
  }
  final branch = status.currentBranch.trim();
  final head = status.head.trim();
  final dirty = status.dirty ? '*' : '';
  if (branch.isNotEmpty) {
    return '$branch$dirty';
  }
  if (head.isNotEmpty) {
    return '$head$dirty';
  }
  return 'no git';
}

List<RuntimeGitBranch> composerBranchChoices(RuntimeGitStatus? status) {
  if (status == null || status.error.trim().isNotEmpty) {
    return const [];
  }
  final seen = <String>{};
  final branches = <RuntimeGitBranch>[];
  for (final branch in status.branches) {
    final name = branch.name.trim();
    if (name.isEmpty || !seen.add(name)) {
      continue;
    }
    branches.add(branch);
  }
  return branches;
}

String composerProviderLabel(
  RuntimeSession? session,
  String fallback, {
  ChatModelRoute? activeRoute,
}) {
  final routeProvider = firstNonEmpty([
    activeRoute?.providerLabel ?? '',
    activeRoute?.providerId ?? '',
  ]);
  final provider = session?.provider.trim() ?? '';
  return firstNonEmpty([routeProvider, provider, fallback, 'provider']);
}

String composerModelLabel(
  RuntimeSession? session, {
  ChatModelRoute? activeRoute,
}) {
  final routeModel = activeRoute?.model ?? '';
  if (routeModel.trim().isNotEmpty) {
    return routeModel;
  }
  // Only fall back to the session model when the session provider matches the
  // active route's provider. This prevents showing a stale model from a
  // different LLM provider after switching providers.
  final sessionProvider = session?.provider.trim().toLowerCase() ?? '';
  final routeProviderKeys = <String>[
    activeRoute?.providerId ?? '',
    activeRoute?.providerLabel ?? '',
  ]
      .map((value) => value.trim().toLowerCase())
      .where((value) => value.isNotEmpty);
  final sessionModelBelongsToRoute = sessionProvider.isEmpty ||
      routeProviderKeys.isEmpty ||
      routeProviderKeys.contains(sessionProvider);
  return firstNonEmpty([
    sessionModelBelongsToRoute ? (session?.model ?? '') : '',
    'model',
  ]);
}

ChatModelRoute chatModelRouteForProviderSelection({
  required RuntimeSession? session,
  required RuntimeProviderChoice? choice,
}) {
  // Only reuse the session model when the session is actually using the same
  // provider as the choice. Otherwise the model from a previous provider would
  // leak into the new provider's route, causing the composer to auto-select a
  // model that is not owned by the active LLM provider.
  final sessionModelBelongsToChoice =
      choice == null || sessionUsesProviderChoice(session, choice);
  return ChatModelRoute(
    providerId: firstNonEmpty([
      choice?.id ?? '',
      session?.provider ?? '',
      choice?.provider ?? '',
    ]),
    providerLabel: choice?.displayName ?? '',
    model: firstNonEmpty([
      choice?.model ?? '',
      sessionModelBelongsToChoice ? (session?.model ?? '') : '',
    ]),
    baseUrl: choice?.baseUrl ?? '',
  );
}

String defaultProviderApiKeyEnv({
  required String id,
  required String label,
  required String type,
  required String provider,
  required String baseUrl,
}) {
  final values = [
    id,
    label,
    type,
    provider,
  ].map((value) => value.trim().toLowerCase()).toSet();
  final host = Uri.tryParse(baseUrl.trim())?.host.trim().toLowerCase() ?? '';
  if (values.any((value) =>
          value == 'deepseek' ||
          value == 'deep-seek' ||
          value == 'deep_seek') ||
      host == 'api.deepseek.com') {
    return 'DEEPSEEK_API_KEY';
  }
  if (values.any((value) =>
          value == 'zai' ||
          value == 'z.ai' ||
          value == 'z-ai' ||
          value == 'z_ai' ||
          value == 'bigmodel' ||
          value == 'bigmodel.cn' ||
          value == 'glm') ||
      host == 'api.z.ai' ||
      host == 'open.bigmodel.cn') {
    return 'ZAI_API_KEY';
  }
  return '';
}

RuntimeProviderChoice? activeProviderChoice(
  List<RuntimeProviderChoice> choices,
  RuntimeSession? session,
) {
  for (final choice in choices) {
    if (!choice.enabled) {
      continue;
    }
    if (choice.active) {
      return choice;
    }
  }
  final provider = session?.provider.trim().toLowerCase() ?? '';
  if (provider.isEmpty) {
    return null;
  }
  for (final choice in choices) {
    if (!choice.enabled) {
      continue;
    }
    final keys = [
      choice.id,
      choice.label,
      choice.provider,
    ].map((value) => value.trim().toLowerCase());
    if (keys.contains(provider)) {
      return choice;
    }
  }
  return null;
}

List<RuntimeProviderChoice> enabledProviderChoices(
  List<RuntimeProviderChoice> choices,
) {
  return choices
      .where((choice) => choice.id.trim().isNotEmpty && choice.enabled)
      .toList(growable: false);
}

RuntimeProviderChoice? preferredEnabledProviderChoice(
  List<RuntimeProviderChoice> choices,
  RuntimeSession? session,
) {
  final enabled = enabledProviderChoices(choices);
  if (enabled.isEmpty) {
    return null;
  }
  final active = activeProviderChoice(enabled, session);
  if (active != null) {
    return active;
  }
  final fallbackKeys = [
    session?.provider ?? '',
  ]
      .map((value) => value.trim().toLowerCase())
      .where((value) => value.isNotEmpty);
  for (final key in fallbackKeys) {
    for (final choice in enabled) {
      final keys = [
        choice.id,
        choice.label,
        choice.provider,
      ].map((value) => value.trim().toLowerCase());
      if (keys.contains(key)) {
        return choice;
      }
    }
  }
  for (final choice in enabled) {
    if (choice.available) {
      return choice;
    }
  }
  return enabled.first;
}

bool sessionUsesProviderChoice(
  RuntimeSession? session,
  RuntimeProviderChoice choice,
) {
  final provider = session?.provider.trim().toLowerCase() ?? '';
  if (provider.isEmpty) {
    return false;
  }
  final keys = [
    choice.id,
    choice.label,
    choice.provider,
  ].map((value) => value.trim().toLowerCase());
  return keys.contains(provider);
}

/// Returns true when [route]'s provider keys match any of [choice]'s
/// provider keys. Returns false when [route] has provider keys but [choice]
/// is null or does not match, indicating the route was set under a different
/// LLM provider.
bool routeBelongsToProviderChoice(
  ChatModelRoute? route,
  RuntimeProviderChoice? choice,
) {
  if (choice == null) {
    return true;
  }
  final routeProviderKeys = <String>[
    route?.providerId ?? '',
    route?.providerLabel ?? '',
    route?.baseUrl ?? '',
  ].map((v) => v.trim().toLowerCase()).where((v) => v.isNotEmpty).toSet();
  if (routeProviderKeys.isEmpty) {
    return true;
  }
  final choiceKeys = <String>[
    choice.id,
    choice.label,
    choice.provider,
    choice.displayName,
    choice.baseUrl,
  ].map((v) => v.trim().toLowerCase()).where((v) => v.isNotEmpty);
  return choiceKeys.any(routeProviderKeys.contains);
}

ConversationDisplayMode resolveConversationDisplayMode(
  RuntimeProviderChoice? choice, {
  RuntimeSession? session,
}) {
  // The chat conversation UI now uses the Codex provider's display contract as
  // the provider-independent standard. Provider-specific stream parsers can
  // still normalize incoming events before they become ConversationElement
  // instances, but once the Flutter conversation adapter renders a turn it
  // should use one consistent grouping/interface for every provider.
  return ConversationDisplayMode.codex;
}

List<String> composerModelChoices(
  RuntimeSession? session,
  List<RuntimeProviderChoice> choices,
  List<String> providerModels, {
  ChatModelRoute? activeRoute,
}) {
  final active = activeProviderChoiceForRoute(choices, session, activeRoute);

  // Exclude the route's model when it was set under a different provider.
  // This prevents the composer from auto-selecting a model that doesn't
  // belong to the currently active LLM provider.
  final routeModelBelongsToProvider =
      _routeModelBelongsToProviderChoice(activeRoute, active);

  final values = <String>[
    routeModelBelongsToProvider ? (activeRoute?.model ?? '') : '',
    ...providerModels,
    active?.model ?? '',
  ];
  final seen = <String>{};
  final models = <String>[];
  for (final value in values) {
    final trimmed = value.trim();
    if (trimmed.isEmpty) {
      continue;
    }
    final key = trimmed.toLowerCase();
    if (seen.add(key)) {
      models.add(trimmed);
    }
  }
  return models;
}

/// Returns true when [activeRoute] belongs to [choice] or [choice] is null.
/// Used to filter out stale model references that were set under a different
/// LLM provider.
bool _routeModelBelongsToProviderChoice(
  ChatModelRoute? activeRoute,
  RuntimeProviderChoice? choice,
) {
  if (activeRoute == null || choice == null) {
    return true;
  }
  final routeProviderKeys = <String>[
    activeRoute.providerId,
    activeRoute.providerLabel,
    activeRoute.baseUrl,
  ].map((v) => v.trim().toLowerCase()).where((v) => v.isNotEmpty);
  if (routeProviderKeys.isEmpty) {
    return false;
  }
  final choiceKeys = <String>[
    choice.id,
    choice.label,
    choice.provider,
    choice.displayName,
    choice.baseUrl,
  ].map((v) => v.trim().toLowerCase()).where((v) => v.isNotEmpty);
  return choiceKeys.any(routeProviderKeys.contains);
}

RuntimeProviderChoice? activeProviderChoiceForRoute(
  List<RuntimeProviderChoice> choices,
  RuntimeSession? session,
  ChatModelRoute? activeRoute,
) {
  final routeKeys = [
    activeRoute?.providerId ?? '',
    activeRoute?.providerLabel ?? '',
    activeRoute?.baseUrl ?? '',
  ]
      .map((value) => value.trim().toLowerCase())
      .where((value) => value.isNotEmpty)
      .toSet();
  if (routeKeys.isNotEmpty) {
    for (final choice in choices) {
      if (!choice.enabled) {
        continue;
      }
      final choiceKeys = [
        choice.id,
        choice.label,
        choice.provider,
        choice.displayName,
        choice.baseUrl,
      ]
          .map((value) => value.trim().toLowerCase())
          .where((value) => value.isNotEmpty);
      if (choiceKeys.any(routeKeys.contains)) {
        return choice;
      }
    }
  }
  return activeProviderChoice(choices, session);
}

List<RuntimeProviderChoice> markActiveProviderChoice(
  List<RuntimeProviderChoice> choices,
  String activeId,
) {
  final normalized = activeId.trim().toLowerCase();
  return [
    for (final choice in choices)
      choice.copyWith(
        active: [
          choice.id,
          choice.label,
          choice.provider,
        ].map((value) => value.trim().toLowerCase()).contains(normalized),
      ),
  ];
}

/// Normalises assistant text for display in the conversation UI.
///
/// Removes trailing newlines and whitespace that would create unwanted empty
/// visual gaps between the assistant's text and subsequent elements like tool
/// calls, especially when streamed from local/vLLM providers.
///
/// Also strips all known tool call markup formats that can leak into the
/// visible text output, such as:
///   - <tool_call>...</tool_call> / <tool_calls>...</tool_calls> (vLLM XML wrappers)
///   - function=NAME><parameter=K>...</parameter>            (orphaned vLLM fragments)
///   - <function=NAME>...</function>                         (qwen3xml inline)
///   - <invoke name="NAME"><parameter name="K">V</parameter>...</invoke> (hermes)
///   - <invoke name="NAME">...</invoke>                      (hermes short)
///   - [TOOL_CALLS][{"name":"NAME","arguments":{...}}]       (mistral)
///   - <tool_code>...</tool_code>                            (legacy)
String _normaliseAssistantTextForDisplay(String text) {
  var result = text;

  // Layer 0: <tool_call>...</tool_call> and <tool_calls>...</tool_calls>
  // wrappers. This must run before the inner XML/JSON formats so empty
  // wrappers are not left visible. vLLM-compatible parsers vary in case and
  // can emit plural wrappers.
  result = result.replaceAll(
      RegExp(r'<\s*tool_calls?\b[^>]*>.*?(?:<\s*/\s*tool_calls?\s*>|$)',
          dotAll: true, caseSensitive: false),
      '');

  // Layer 1: orphaned or complete <function=...>...</function> fragments.
  // vLLM streams can fail after the opening tag was already consumed by a
  // previous chunk, leaving visible text like function=bash><parameter=...
  result = result.replaceAll(
      RegExp(
          r'''(?:<\s*function\s*=\s*["']?[^>"']+["']?\s*>.*?(?:<\s*/\s*function(?:\s*=\s*[^>]*)?\s*>|$)|(?:^|\s)function\s*=\s*["']?[^>"']+["']?\s*>.*?(?:(?:<\s*/\s*function(?:\s*=\s*[^>]*)?\s*>(?:<\s*/\s*tool_calls?\s*>)?)|<\s*/\s*tool_calls?\s*>|$)\s*)''',
          dotAll: true, caseSensitive: false),
      '');

  // Layer 1b: orphaned parameter fragments when the stream starts even later.
  result = result.replaceAll(
      RegExp(
          r'''(?:<\s*parameter\s*=\s*["']?[^>"']+["']?\s*>.*?(?:<\s*/\s*parameter(?:\s*=\s*[^>]*)?\s*>|$)|(?:^|\s)parameter\s*=\s*["']?[^>"']+["']?\s*>.*?(?:(?:<\s*/\s*parameter(?:\s*=\s*[^>]*)?\s*>(?:<\s*/\s*function(?:\s*=\s*[^>]*)?\s*>)?(?:<\s*/\s*tool_calls?\s*>)?)|(?:<\s*/\s*function(?:\s*=\s*[^>]*)?\s*>(?:<\s*/\s*tool_calls?\s*>)?)|<\s*/\s*tool_calls?\s*>|$)\s*)''',
          dotAll: true, caseSensitive: false),
      '');

  // Layer 2: <invoke name="...">...</invoke> (hermes format)
  result = result.replaceAll(
      RegExp(
          r'''<\s*invoke\s+name\s*=\s*["'][^"']*["'][^>]*>.*?<\s*/\s*invoke\s*>''',
          dotAll: true, caseSensitive: false),
      '');

  // Layer 3: [TOOL_CALLS][...] (mistral format)
  result = result.replaceAll(
      RegExp(r'\[TOOL_CALLS\]\[.*?\]', dotAll: true, caseSensitive: false), '');

  // Layer 4: <tool_code>...</tool_code> (legacy)
  result = result.replaceAll(
      RegExp(r'<\s*tool_code\b[^>]*>.*?<\s*/\s*tool_code\s*>',
          dotAll: true, caseSensitive: false),
      '');

  // Layer 5: dangling close tags from partial stream chunks.
  result = result.replaceAll(
      RegExp(
          r'<\s*/\s*(?:parameter|function)(?:\s*=\s*[^>]*)?\s*>|<\s*/\s*tool_calls?\s*>',
          dotAll: true,
          caseSensitive: false),
      '');

  // Layer 5b: orphaned named close-tag tails from chunk boundaries. For
  // example, a split </function=bash> close tag can leave just "=bash>" visible
  // after the preceding "</function" fragment was already filtered. A split
  // </function=grep_search> can also leave just "grep_search>" if the slash,
  // tag name, and equals sign were consumed in a previous chunk. Some streams
  // can also leave a short prefix like "t=todo_write>".
  result = result.replaceAllMapped(
      RegExp(
          r'(^|\s)(?:=\s*[A-Za-z_][\w.-]*|[A-Za-z_][\w.-]*\s*=\s*[A-Za-z_][\w.-]*[_-][\w.-]*|[A-Za-z_][\w.-]*[_-][\w.-]*)\s*>',
          caseSensitive: false),
      (match) => match.group(1) ?? '');

  result = _collapseAdjacentRepeatedAssistantText(result);

  // Strip trailing line whitespace/newlines that always create visual gaps.
  // The markdown/text renderers treat trailing \n\n as extra blank lines,
  // which appear between the assistant text block and the next tool call
  // or activity summary. Preserve ordinary trailing spaces because live
  // token streams can split prose at word boundaries before a tool event.
  result = result.replaceFirst(RegExp(r'[\t ]*[\r\n]+[\t \r\n]*$'), '');

  // Parser-specific optimisations can be added here in the future:
  //   if (toolCallParser == 'hermes') { ... }
  //   if (toolCallParser == 'mistral') { ... }

  return result;
}

String _collapseAdjacentRepeatedAssistantText(String text) {
  var value = text;
  while (true) {
    final collapsed = _collapseWholeAdjacentRepeatedAssistantText(value);
    if (collapsed == value) {
      break;
    }
    value = collapsed;
  }
  return _collapseAdjacentRepeatedAssistantSentences(value);
}

String _collapseWholeAdjacentRepeatedAssistantText(String text) {
  final core = text.trim();
  if (lmStudioRepeatedAssistantTextKey(core).isEmpty) {
    return text;
  }
  final leading = RegExp(r'^\s*').firstMatch(text)?.group(0) ?? '';
  final trailing = RegExp(r'\s*$').firstMatch(text)?.group(0) ?? '';
  for (var i = 1; i < core.length; i++) {
    if (!_assistantRepeatedTextSplitBoundary(core, i)) {
      continue;
    }
    final left = core.substring(0, i).trim();
    final right = core.substring(i).trim();
    final key = lmStudioRepeatedAssistantTextKey(left);
    if (key.isNotEmpty && key == lmStudioRepeatedAssistantTextKey(right)) {
      return '$leading$left$trailing';
    }
  }
  return text;
}

bool _assistantRepeatedTextSplitBoundary(String text, int index) {
  if (index <= 0 || index >= text.length) {
    return false;
  }
  final previous = text.codeUnitAt(index - 1);
  final next = text.codeUnitAt(index);
  return previous == 0x20 ||
      previous == 0x09 ||
      previous == 0x0A ||
      previous == 0x0D ||
      previous == 0x2E ||
      previous == 0x21 ||
      previous == 0x3F ||
      previous == 0x3A ||
      next == 0x20 ||
      next == 0x09 ||
      next == 0x0A ||
      next == 0x0D;
}

String _collapseAdjacentRepeatedAssistantSentences(String text) {
  if (text.trim().isEmpty) {
    return text;
  }
  final pattern = RegExp(r'(\s*[^.!?:\n][^.!?:\n]*[.!?:])(\s*)');
  final buffer = StringBuffer();
  var cursor = 0;
  var lastKey = '';
  var changed = false;

  for (final match in pattern.allMatches(text)) {
    final gap = text.substring(cursor, match.start);
    if (gap.isNotEmpty) {
      buffer.write(gap);
      if (gap.trim().isNotEmpty) {
        lastKey = '';
      }
    }

    final sentence = match.group(1) ?? '';
    final trailing = match.group(2) ?? '';
    final key = lmStudioRepeatedAssistantTextKey(sentence);
    if (key.isNotEmpty && key == lastKey) {
      buffer.write(trailing);
      changed = true;
    } else {
      buffer.write(sentence);
      buffer.write(trailing);
      lastKey = key;
    }
    cursor = match.end;
  }

  if (cursor == 0) {
    return text;
  }
  buffer.write(text.substring(cursor));
  return changed ? buffer.toString() : text;
}
