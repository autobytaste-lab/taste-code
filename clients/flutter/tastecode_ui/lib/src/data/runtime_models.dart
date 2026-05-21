// Extracted from main.dart to keep UI components and runtime models maintainable.
import 'dart:async';
import 'dart:convert';
import 'dart:io' as io;
import 'dart:math' as math;

import 'package:file_selector/file_selector.dart';
import 'package:flutter/foundation.dart';
import 'package:flutter/material.dart';
import 'package:http/http.dart' as http;
import 'package:xterm/xterm.dart';

import '../design/tokens.dart';
import '../domain/right_panel_protocol.dart';
import '../domain/workflow_modes.dart';
import 'file_entry.dart';
import 'mobile_runtime_models.dart';
import 'runtime_pairing.dart';
import 'todo_models.dart';
import 'turn_summary.dart';

enum MessageRole { user, assistant }

enum ConversationElementKind { text, reasoning, tool, ask }

enum ConversationDisplayMode { auto, codex, lmstudio }

ConversationDisplayMode normalizeConversationDisplayMode(String value) {
  final normalized = value.trim().toLowerCase().replaceAll('_', '-');
  switch (normalized) {
    case 'lmstudio':
    case 'lm-studio':
    case 'local':
      return ConversationDisplayMode.lmstudio;
    case 'codex':
    case 'openai':
      return ConversationDisplayMode.codex;
    default:
      return ConversationDisplayMode.auto;
  }
}

String conversationDisplayModeValue(ConversationDisplayMode mode) {
  switch (mode) {
    case ConversationDisplayMode.lmstudio:
      return 'lmstudio';
    case ConversationDisplayMode.codex:
      return 'codex';
    case ConversationDisplayMode.auto:
      return 'auto';
  }
}

String previewText(String raw, {int max = 120}) {
  final compact = raw.trim().replaceAll(RegExp(r'\s+'), ' ');
  if (compact.length <= max) {
    return compact;
  }
  return '${compact.substring(0, max).trim()}...';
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
    );
  }

  static const empty = ChatModelRoute();

  final String providerId;
  final String providerLabel;
  final String model;
  final String baseUrl;
  final String modelProfileId;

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
    };
  }

  ChatModelRoute copyWith({
    String? providerId,
    String? providerLabel,
    String? model,
    String? baseUrl,
    String? modelProfileId,
  }) {
    return ChatModelRoute(
      providerId: providerId ?? this.providerId,
      providerLabel: providerLabel ?? this.providerLabel,
      model: model ?? this.model,
      baseUrl: baseUrl ?? this.baseUrl,
      modelProfileId: modelProfileId ?? this.modelProfileId,
    );
  }

  @override
  bool operator ==(Object other) {
    return other is ChatModelRoute &&
        other.providerId == providerId &&
        other.providerLabel == providerLabel &&
        other.model == model &&
        other.baseUrl == baseUrl &&
        other.modelProfileId == modelProfileId;
  }

  @override
  int get hashCode => Object.hash(
        providerId,
        providerLabel,
        model,
        baseUrl,
        modelProfileId,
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
  bool superpowerBootstrapped = false;
  bool contextOverLimitNoticeShown = false;
  String activeInput = '';
  String status;
  final compactionNoticeKeys = <String>{};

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
      if (message.text.trim().isNotEmpty) {
        return previewText(message.text, max: 140);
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

  bool get hasLiveWork => busy || queuedInputs.isNotEmpty;

  bool get canStop => busy && activeTurnSubscription != null;

  bool get isReusableEmptyChat {
    return activeSkills.isEmpty &&
        messages.isEmpty &&
        toolFeed.isEmpty &&
        queuedInputs.isEmpty &&
        activeAssistant == null &&
        !superpowerBootstrapped &&
        !busy;
  }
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

List<ProjectChatHistoryItem> filterArchivedChatHistory(
  Iterable<ProjectChatHistoryItem> history,
  Set<String> archivedIds,
) {
  return dedupeProjectChatHistory([
    for (final item in history)
      if (!archivedIds.contains(item.chatId.trim())) item,
  ]);
}

List<ProjectChatHistoryItem> dedupeProjectChatHistory(
  Iterable<ProjectChatHistoryItem> history,
) {
  final byId = <String, ProjectChatHistoryItem>{};
  final firstIndexById = <String, int>{};
  var index = 0;
  for (final item in history) {
    final id = item.chatId.trim();
    if (id.isEmpty) {
      index++;
      continue;
    }
    final existing = byId[id];
    firstIndexById.putIfAbsent(id, () => index);
    if (existing == null || _projectHistoryItemIsBetter(item, existing)) {
      byId[id] = item;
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

List<ProjectChatHistoryItem> mergeProjectChatHistory({
  required Iterable<ProjectChatHistoryItem> local,
  required Iterable<ProjectChatHistoryItem> saved,
  Set<String> archivedIds = const <String>{},
}) {
  final visibleLocal = filterArchivedChatHistory(local, archivedIds);
  final visibleSaved = filterArchivedChatHistory(saved, archivedIds);
  final savedWithoutLocalMirrors = <ProjectChatHistoryItem>[
    for (final item in visibleSaved)
      if (!_savedHistoryMirrorsLiveLocalChat(item, visibleLocal)) item,
  ];
  return sortProjectChatHistoryByCreatedDesc(
    dedupeProjectChatHistory([
      ...visibleLocal,
      ...savedWithoutLocalMirrors,
    ]),
  );
}

List<ProjectChatHistoryItem> sortProjectChatHistoryByCreatedDesc(
  Iterable<ProjectChatHistoryItem> history,
) {
  final sorted = history.toList();
  sorted.sort((a, b) {
    final byActivity =
        _historySortActivityTime(b).compareTo(_historySortActivityTime(a));
    if (byActivity != 0) {
      return byActivity;
    }
    final byCreated = b.createdAt.compareTo(a.createdAt);
    if (byCreated != 0) {
      return byCreated;
    }
    final byLocal = _localChatSortRank(a).compareTo(_localChatSortRank(b));
    if (byLocal != 0) {
      return byLocal;
    }
    return b.chatId.compareTo(a.chatId);
  });
  return sorted;
}

DateTime _historySortActivityTime(ProjectChatHistoryItem item) {
  // Running conversations are updated frequently while tokens/tools stream in.
  // Sorting those rows by updatedAt makes the sidebar jump during an active
  // turn. Keep their list position anchored to their stable creation time until
  // the conversation is no longer running; completed chats still sort by latest
  // activity so fresh finished work can rise naturally.
  return item.running ? item.createdAt : item.updatedAt;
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
        (!candidate.active && !candidate.running) ||
        candidate.userCount <= 0 ||
        saved.userCount <= 0) {
      continue;
    }
    if (_normalizedHistoryText(candidate.title) !=
        _normalizedHistoryText(saved.title)) {
      continue;
    }
    if (candidate.userCount != saved.userCount) {
      continue;
    }
    // A running local chat may receive a persisted server id/fork snapshot while
    // another project is removed from the sidebar. The local active turn often
    // has not committed its assistant message yet, so strict assistant/message
    // counts let the saved snapshot appear as a duplicate of the current chat.
    // Treat matching live local chats as authoritative until the turn finishes.
    if (candidate.running || candidate.active || saved.running) {
      return true;
    }
    if (saved.assistantCount <= candidate.assistantCount &&
        saved.messageCount <= candidate.messageCount) {
      return true;
    }
  }
  return false;
}

String _normalizedHistoryText(String value) {
  return value.trim().replaceAll(RegExp(r'\s+'), ' ').toLowerCase();
}

String chatEndUserDisplayText(String text, {String fallback = ''}) {
  final trimmed = text.trim();
  final compact = trimmed.replaceAll(RegExp(r'\s+'), ' ');
  for (final pattern in const [
    r'^Start brainstorming:\s*(.+)$',
    r'^Start live Superpower mode:\s*(.+)$',
    r'^Start Superpower workflow:\s*(.+)$',
  ]) {
    final match = RegExp(pattern, caseSensitive: false).firstMatch(compact);
    final prompt = match?.group(1)?.trim() ?? '';
    if (prompt.isNotEmpty) {
      return prompt;
    }
  }
  final fallbackCompact = fallback.trim().replaceAll(RegExp(r'\s+'), ' ');
  if (compact == 'Start brainstorming' ||
      compact == 'Start live Superpower mode' ||
      compact == 'Start Superpower workflow') {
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
  ConversationElement.text(String text)
      : kind = ConversationElementKind.text,
        toolKey = '',
        _textBuffer = StringBuffer(text),
        _textCache = text,
        tool = null,
        ask = null;

  ConversationElement.reasoning(String text)
      : kind = ConversationElementKind.reasoning,
        toolKey = '',
        _textBuffer = StringBuffer(text),
        _textCache = text,
        tool = null,
        ask = null;

  ConversationElement.tool(RuntimeTool value)
      : kind = ConversationElementKind.tool,
        toolKey = value.key,
        _textBuffer = StringBuffer(),
        _textCache = '',
        tool = value,
        ask = null;

  ConversationElement.ask(RuntimeAsk value)
      : kind = ConversationElementKind.ask,
        toolKey = '',
        _textBuffer = StringBuffer(),
        _textCache = '',
        tool = null,
        ask = value;

  final ConversationElementKind kind;
  final String toolKey;
  StringBuffer _textBuffer;
  String? _textCache;
  RuntimeTool? tool;
  RuntimeAsk? ask;

  String get text => _textCache ??= _textBuffer.toString();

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

bool _isAssistantContinuationText(String value) {
  if (value.isEmpty) {
    return false;
  }
  final trimmed = value.trimLeft();
  if (trimmed.isEmpty) {
    return true;
  }
  final firstRune = trimmed.runes.first;
  final first = String.fromCharCode(firstRune);
  final upper = first.toUpperCase();
  final lower = first.toLowerCase();
  final isCasedLetter = upper != lower;
  return !isCasedLetter || first != upper;
}

class ChatMessage {
  ChatMessage.user(
    String text, {
    DateTime? startedAt,
    List<ChatAttachment> attachments = const [],
    this.finishReason = '',
  })  : role = MessageRole.user,
        attachments = List<ChatAttachment>.unmodifiable(attachments),
        conversationDisplayMode = ConversationDisplayMode.codex,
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
      String reasoningText = '',
      this.finishReason = ''})
      : role = MessageRole.assistant,
        attachments = const [],
        _textBuffer = StringBuffer(text),
        _textCache = text,
        _reasoningBuffer = StringBuffer(reasoningText),
        _reasoningCache = reasoningText,
        startedAt = startedAt ?? DateTime.now() {
    if (turnDone) {
      completedAt = this.startedAt;
    }
  }

  final MessageRole role;
  final DateTime startedAt;
  final List<ChatAttachment> attachments;
  final ConversationDisplayMode conversationDisplayMode;
  StringBuffer _textBuffer;
  String? _textCache;
  final StringBuffer _reasoningBuffer;
  String? _reasoningCache;
  int _renderRevision = 0;
  List<ConversationElement>? _displayElementsCache;
  String? _copyTextCache;
  bool turnDone;
  DateTime? completedAt;
  final tools = <String, RuntimeTool>{};
  final asks = <RuntimeAsk>[];
  final elements = <ConversationElement>[];
  RuntimeWorkforce? workforce;
  TurnToolSummary? turnSummary;
  bool turnChangesReverted = false;
  bool turnChangeActionRunning = false;
  String turnChangeActionError = '';
  String finishReason;

  String get text => _textCache ??= _textBuffer.toString();

  String get reasoningText => _reasoningCache ??= _reasoningBuffer.toString();

  bool get usesLMStudioConversationDisplay =>
      conversationDisplayMode == ConversationDisplayMode.lmstudio;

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
      segments.add(copySegment);
    }
    final value = segments.join('\n\n');
    if (value.trim().isNotEmpty) {
      return _copyTextCache = value;
    }
    return _copyTextCache = usesLMStudioConversationDisplay ? '' : text;
  }

  Duration elapsed([DateTime? now]) {
    final end = completedAt ?? now ?? DateTime.now();
    final duration = end.difference(startedAt);
    return duration.isNegative ? Duration.zero : duration;
  }

  void markTurnDone([DateTime? at]) {
    turnDone = true;
    completedAt ??= at ?? DateTime.now();
    finishRunningTools();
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

  List<ConversationElement> get displayElements {
    final cached = _displayElementsCache;
    if (cached != null) {
      return cached;
    }
    final value = elements.isNotEmpty
        ? List<ConversationElement>.unmodifiable(elements)
        : List<ConversationElement>.unmodifiable([
            if (reasoningText.trim().isNotEmpty)
              ConversationElement.reasoning(reasoningText),
            if (text.trim().isNotEmpty) ConversationElement.text(text),
            for (final tool in tools.values) ConversationElement.tool(tool),
            for (final ask in asks) ConversationElement.ask(ask),
          ]);
    return _displayElementsCache = value;
  }

  void appendText(String value) {
    if (value.isEmpty) {
      return;
    }
    final target = elements.isEmpty ? null : elements.last;
    final needsTurnBreak = target != null &&
        target.kind != ConversationElementKind.text &&
        text.trim().isNotEmpty &&
        !text.endsWith('\n') &&
        !value.startsWith('\n');
    if (needsTurnBreak) {
      _textBuffer.write('\n');
    }
    _textBuffer.write(value);
    _textCache = null;
    if (target != null && target.kind == ConversationElementKind.text) {
      target.appendText(value);
      _markRenderDirty();
      return;
    }
    elements.add(ConversationElement.text(value));
    _markRenderDirty();
  }

  ConversationElement? _latestTextElementBeforeTrailingActions() {
    for (var index = elements.length - 1; index >= 0; index -= 1) {
      final element = elements[index];
      switch (element.kind) {
        case ConversationElementKind.tool:
        case ConversationElementKind.ask:
          continue;
        case ConversationElementKind.text:
          return element;
        case ConversationElementKind.reasoning:
          return null;
      }
    }
    return null;
  }

  void appendReasoning(String value) {
    if (value.isEmpty) {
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
    elements.add(ConversationElement.reasoning(value));
    _markRenderDirty();
  }

  void setText(String value) {
    text = value;
    if (value.trim().isEmpty) {
      return;
    }
    elements.add(ConversationElement.text(value));
    _markRenderDirty();
  }

  void insertTextBeforeToolsWhenEmpty(String value) {
    if (value.trim().isEmpty) {
      return;
    }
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
    final merged = mergeRuntimeTool(tools[tool.key], tool);
    tools[merged.key] = merged;
    for (final element in elements) {
      if (element.kind == ConversationElementKind.tool &&
          element.toolKey == merged.key) {
        element.tool = merged;
        _markRenderDirty();
        return;
      }
    }
    elements.add(ConversationElement.tool(merged));
    _markRenderDirty();
  }

  void appendAsk(RuntimeAsk ask) {
    asks.add(ask);
    elements.add(ConversationElement.ask(ask));
    _markRenderDirty();
  }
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
  if (output.startsWith(existing)) {
    final suffix = output.substring(existing.length);
    return assistant.usesLMStudioConversationDisplay ? suffix.trim() : suffix;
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
    final image = rawType == 'image' ||
        _bool(json['isImage']) ||
        isImageAttachmentPath(path);
    return ChatAttachment(
      path: path,
      name: _string(json['name'], fallback: _basename(path)).trim(),
      isImage: image,
      temporary: _bool(json['temporary']),
      type: image ? ChatAttachmentType.image : ChatAttachmentType.file,
    );
  }

  final String path;
  final String name;
  final bool isImage;
  final bool temporary;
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
  });

  final int id;
  final String input;
  final String displayText;
  final List<ChatAttachment> attachments;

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

bool chatHasWorkforceTracking(ChatConversation chat) {
  final workforce = chat.activeAssistant?.workforce;
  return workforce != null && !workforce.isEmpty;
}

bool shouldApplyWorkforceUpdateToChat({
  required ChatConversation chat,
  required RuntimeWorkforce workforce,
}) {
  return chatHasWorkforceTracking(chat) && !workforce.isEmpty;
}

RuntimeWorkforce scopedWorkforceForChatUpdate({
  required ChatConversation chat,
  required RuntimeWorkforce workforce,
}) {
  final tracked = chat.activeAssistant?.workforce;
  if (tracked == null ||
      tracked.isEmpty ||
      workforce.isEmpty ||
      isDirectWorkforceEvent(workforce)) {
    return workforce;
  }
  return workforce.filterToTracked(tracked);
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
  return chatHasWorkforceTracking(chat) || isDirectWorkforceEvent(workforce);
}

bool isUnknownSuperpowerCommandOutput({
  required String activeInput,
  required String output,
}) {
  if (!isSuperpowerSlashPrompt(activeInput)) {
    return false;
  }
  final normalized = output.trim().toLowerCase();
  return normalized == 'unknown command: /superpower' ||
      normalized == 'unknown command: /superpowers' ||
      normalized.contains('unknown command /superpower') ||
      normalized.contains('unknown command /superpowers');
}

String superpowerBackendCompatibilityMessage() {
  return 'Superpower mode needs a newer TasteCode runtime with the bundled '
      'Superpower plugin enabled. Restart the TasteCode runtime from this '
      'workspace, then try Superpower mode again.';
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

String composerProviderLabel(RuntimeSession? session, String fallback) {
  final provider = session?.provider.trim() ?? '';
  return firstNonEmpty([provider, fallback, 'provider']);
}

String composerModelLabel(RuntimeSession? session) {
  return firstNonEmpty([session?.model ?? '', 'model']);
}

RuntimeProviderChoice? activeProviderChoice(
  List<RuntimeProviderChoice> choices,
  RuntimeSession? session,
) {
  for (final choice in choices) {
    if (choice.active) {
      return choice;
    }
  }
  final provider = session?.provider.trim().toLowerCase() ?? '';
  if (provider.isEmpty) {
    return null;
  }
  for (final choice in choices) {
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

ConversationDisplayMode resolveConversationDisplayMode(
  RuntimeProviderChoice? choice, {
  RuntimeSession? session,
}) {
  final explicit = normalizeConversationDisplayMode(
    choice?.conversationDisplay ?? '',
  );
  if (explicit != ConversationDisplayMode.auto) {
    return explicit;
  }
  if (_providerChoiceLooksLMStudioLike(choice, session: session)) {
    return ConversationDisplayMode.lmstudio;
  }
  return ConversationDisplayMode.codex;
}

bool _providerChoiceLooksLMStudioLike(
  RuntimeProviderChoice? choice, {
  RuntimeSession? session,
}) {
  final values = <String>[
    choice?.id ?? '',
    choice?.label ?? '',
    choice?.provider ?? '',
    choice?.type ?? '',
    session?.provider ?? '',
  ].map((value) => value.trim().toLowerCase()).toList();
  if (choice?.local == true ||
      values.any((value) =>
          value == 'local' ||
          value == 'lmstudio' ||
          value == 'lm-studio' ||
          value == 'vmlx' ||
          value == 'mlx-studio' ||
          value == 'openai-compatible')) {
    return true;
  }
  if ((choice?.openAIAPI.trim().toLowerCase() ?? '') == 'responses' &&
      _providerBaseUrlLooksLocal(choice?.baseUrl ?? '')) {
    return true;
  }
  return false;
}

bool _providerBaseUrlLooksLocal(String value) {
  final uri = Uri.tryParse(value.trim());
  final host = uri?.host.trim().toLowerCase() ?? '';
  if (host.isEmpty) {
    return false;
  }
  return host == 'localhost' ||
      host == '127.0.0.1' ||
      host == '::1' ||
      host.startsWith('192.168.') ||
      host.startsWith('10.') ||
      RegExp(r'^172\.(1[6-9]|2\d|3[0-1])\.').hasMatch(host);
}

List<String> composerModelChoices(
  RuntimeSession? session,
  List<RuntimeProviderChoice> choices,
  List<String> providerModels,
) {
  final active = activeProviderChoice(choices, session);
  final values = <String>[
    session?.model ?? '',
    ...providerModels,
    active?.model ?? '',
    for (final choice in choices)
      if (choice.active) choice.model,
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

class RuntimeWorkspaceEntry {
  RuntimeWorkspaceEntry({required this.name, required this.path});

  factory RuntimeWorkspaceEntry.fromJson(Map<String, dynamic> json) {
    final path = normalizeWorkspacePath(_string(json['path']));
    final name = _string(json['name'], fallback: projectNameFromPath(path));
    return RuntimeWorkspaceEntry(name: name, path: path);
  }

  final String name;
  final String path;

  Map<String, dynamic> toJson() => {'name': name, 'path': path};
}

class RuntimeWorkspaceList {
  RuntimeWorkspaceList({required this.workspaces, this.workspace});

  factory RuntimeWorkspaceList.fromJson(Map<String, dynamic> json) {
    return RuntimeWorkspaceList(
      workspace: json['workspace'] == null
          ? null
          : RuntimeWorkspaceEntry.fromJson(_jsonMap(json['workspace'])),
      workspaces: _list(json['workspaces'])
          .map((item) => RuntimeWorkspaceEntry.fromJson(_jsonMap(item)))
          .where((workspace) => workspace.path.trim().isNotEmpty)
          .toList(),
    );
  }

  final RuntimeWorkspaceEntry? workspace;
  final List<RuntimeWorkspaceEntry> workspaces;
}

class RuntimeAuthProvider {
  RuntimeAuthProvider({
    required this.id,
    required this.label,
    required this.type,
    required this.enabled,
    this.loginUrl = '',
    this.required = false,
    this.nativeProviders = const [],
  });

  factory RuntimeAuthProvider.fromJson(Map<String, dynamic> json) {
    return RuntimeAuthProvider(
      id: _string(json['id']),
      label: _string(json['label'], fallback: _string(json['id'])),
      type: _string(json['type']),
      enabled: _bool(json['enabled']),
      loginUrl: _string(json['loginUrl'] ?? json['login_url']),
      required: _bool(json['required']),
      nativeProviders:
          _stringList(json['nativeProviders'] ?? json['native_providers'])
              .map((value) => value.trim())
              .where((value) => value.isNotEmpty)
              .toList(growable: false),
    );
  }

  final String id;
  final String label;
  final String type;
  final bool enabled;
  final String loginUrl;
  final bool required;
  final List<String> nativeProviders;
}

class RuntimeAuthUser {
  RuntimeAuthUser({
    required this.id,
    required this.primaryEmail,
    required this.displayName,
    this.avatarUrl = '',
  });

  factory RuntimeAuthUser.fromJson(Map<String, dynamic> json) {
    return RuntimeAuthUser(
      id: _string(json['id']),
      primaryEmail: _string(json['primary_email'] ?? json['primaryEmail']),
      displayName: _string(json['display_name'] ?? json['displayName']),
      avatarUrl: _string(json['avatar_url'] ?? json['avatarUrl']),
    );
  }

  final String id;
  final String primaryEmail;
  final String displayName;
  final String avatarUrl;
}

class RuntimeAuthIdentity {
  RuntimeAuthIdentity({
    required this.id,
    required this.userId,
    required this.provider,
    required this.providerSubject,
    this.email = '',
    this.emailVerified = false,
    this.displayName = '',
    this.avatarUrl = '',
    this.tailnetUser = '',
    this.tailnetDevice = '',
    this.tailnetNodeId = '',
    this.groups = const [],
  });

  factory RuntimeAuthIdentity.fromJson(Map<String, dynamic> json) {
    return RuntimeAuthIdentity(
      id: _string(json['id']),
      userId: _string(json['user_id'] ?? json['userId']),
      provider: _string(json['provider']),
      providerSubject:
          _string(json['provider_subject'] ?? json['providerSubject']),
      email: _string(json['email']),
      emailVerified: _bool(json['email_verified'] ?? json['emailVerified']),
      displayName: _string(json['display_name'] ?? json['displayName']),
      avatarUrl: _string(json['avatar_url'] ?? json['avatarUrl']),
      tailnetUser: _string(json['tailnet_user'] ?? json['tailnetUser']),
      tailnetDevice: _string(json['tailnet_device'] ?? json['tailnetDevice']),
      tailnetNodeId: _string(json['tailnet_node_id'] ?? json['tailnetNodeId']),
      groups: _stringList(json['groups']),
    );
  }

  final String id;
  final String userId;
  final String provider;
  final String providerSubject;
  final String email;
  final bool emailVerified;
  final String displayName;
  final String avatarUrl;
  final String tailnetUser;
  final String tailnetDevice;
  final String tailnetNodeId;
  final List<String> groups;
}

class RuntimeAuthSessionInfo {
  RuntimeAuthSessionInfo({
    required this.id,
    required this.userId,
    required this.identityId,
    required this.provider,
    required this.expiresAt,
  });

  factory RuntimeAuthSessionInfo.fromJson(Map<String, dynamic> json) {
    return RuntimeAuthSessionInfo(
      id: _string(json['id']),
      userId: _string(json['user_id'] ?? json['userId']),
      identityId: _string(json['identity_id'] ?? json['identityId']),
      provider: _string(json['provider']),
      expiresAt:
          DateTime.tryParse(_string(json['expires_at'] ?? json['expiresAt'])) ??
              DateTime.fromMillisecondsSinceEpoch(0),
    );
  }

  final String id;
  final String userId;
  final String identityId;
  final String provider;
  final DateTime expiresAt;
}

class RuntimeAuthState {
  RuntimeAuthState({
    required this.authenticated,
    this.session,
    this.user,
    this.identity,
  });

  factory RuntimeAuthState.fromJson(Map<String, dynamic> json) {
    final sessionJson = _jsonMap(json['session']);
    final userJson = _jsonMap(json['user']);
    final identityJson = _jsonMap(json['identity']);
    return RuntimeAuthState(
      authenticated: _bool(json['authenticated']),
      session: sessionJson.isEmpty
          ? null
          : RuntimeAuthSessionInfo.fromJson(sessionJson),
      user: userJson.isEmpty ? null : RuntimeAuthUser.fromJson(userJson),
      identity: identityJson.isEmpty
          ? null
          : RuntimeAuthIdentity.fromJson(identityJson),
    );
  }

  final bool authenticated;
  final RuntimeAuthSessionInfo? session;
  final RuntimeAuthUser? user;
  final RuntimeAuthIdentity? identity;
}

class RuntimeAuthLoginResult extends RuntimeAuthState {
  RuntimeAuthLoginResult({
    required this.token,
    required RuntimeAuthSessionInfo session,
    required RuntimeAuthUser user,
    required RuntimeAuthIdentity identity,
  }) : super(
          authenticated: true,
          session: session,
          user: user,
          identity: identity,
        );

  factory RuntimeAuthLoginResult.fromJson(Map<String, dynamic> json) {
    return RuntimeAuthLoginResult(
      token: _string(json['token']),
      session: RuntimeAuthSessionInfo.fromJson(_jsonMap(json['session'])),
      user: RuntimeAuthUser.fromJson(_jsonMap(json['user'])),
      identity: RuntimeAuthIdentity.fromJson(_jsonMap(json['identity'])),
    );
  }

  final String token;
}

class RuntimeAuthExchangeResult {
  RuntimeAuthExchangeResult({
    required this.token,
    required this.session,
    required this.user,
    required this.identity,
  });

  factory RuntimeAuthExchangeResult.fromJson(Map<String, dynamic> json) {
    return RuntimeAuthExchangeResult(
      token: _string(json['token']),
      session: RuntimeAuthSessionInfo.fromJson(_jsonMap(json['session'])),
      user: RuntimeAuthUser.fromJson(_jsonMap(json['user'])),
      identity: RuntimeAuthIdentity.fromJson(_jsonMap(json['identity'])),
    );
  }

  final String token;
  final RuntimeAuthSessionInfo session;
  final RuntimeAuthUser user;
  final RuntimeAuthIdentity identity;
}

class VoiceTranscription {
  const VoiceTranscription({
    required this.text,
    this.language = '',
    this.model = '',
  });

  factory VoiceTranscription.fromJson(Map<String, dynamic> json) {
    return VoiceTranscription(
      text: _string(json['text']).trim(),
      language: _string(json['language']).trim(),
      model: _string(json['model']).trim(),
    );
  }

  final String text;
  final String language;
  final String model;
}

class TasteCodeApi {
  TasteCodeApi({
    required String baseUrl,
    String? pairingToken,
    String? runtimeAuthToken,
    http.Client? client,
    http.Client Function()? streamClientFactory,
  })  : baseUrl = baseUrl.replaceAll(RegExp(r'/+$'), ''),
        pairingToken = pairingToken?.trim() ?? '',
        runtimeAuthToken = runtimeAuthToken?.trim() ?? '',
        _client = _TasteCodeAuthClient(
          client ?? http.Client(),
          pairingToken: pairingToken?.trim() ?? '',
          runtimeAuthToken: runtimeAuthToken?.trim() ?? '',
        ),
        _streamClientFactory = (() {
          final paired = pairingToken?.trim() ?? '';
          final runtime = runtimeAuthToken?.trim() ?? '';
          final factory = streamClientFactory ?? http.Client.new;
          return () => _TasteCodeAuthClient(
                factory(),
                pairingToken: paired,
                runtimeAuthToken: runtime,
              );
        })();

  final String baseUrl;
  final String pairingToken;
  final String runtimeAuthToken;
  final http.Client _client;
  final http.Client Function() _streamClientFactory;
  String? _gitFallbackTerminalId;
  String _gitFallbackTerminalCWD = '';

  Map<String, dynamic>? get webSocketHeaders {
    final token = runtimeAuthToken.trim().isNotEmpty
        ? runtimeAuthToken.trim()
        : pairingToken.trim();
    if (token.isEmpty) {
      return null;
    }
    return {'Authorization': 'Bearer $token'};
  }

  Future<List<RuntimeAuthProvider>> fetchAuthProviders() async {
    final response = await _client
        .get(_uri('/api/auth/providers'))
        .timeout(const Duration(seconds: 8));
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    final body = _jsonMap(jsonDecode(response.body));
    return _list(body['providers'])
        .map((item) => RuntimeAuthProvider.fromJson(_jsonMap(item)))
        .toList();
  }

  Future<RuntimeAuthState> fetchAuthState() async {
    final response = await _client
        .get(_uri('/api/auth/me'))
        .timeout(const Duration(seconds: 8));
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return RuntimeAuthState.fromJson(_jsonMap(jsonDecode(response.body)));
  }

  Future<RuntimeAuthLoginResult> loginWithTailscale() async {
    final response = await _client
        .post(_uri('/api/auth/tailscale/login'))
        .timeout(const Duration(seconds: 8));
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return RuntimeAuthLoginResult.fromJson(_jsonMap(jsonDecode(response.body)));
  }

  Future<RuntimeAuthLoginResult> loginForDevelopment({
    String email = '',
    String displayName = '',
    String subject = '',
  }) async {
    final response = await _client
        .post(
          _uri('/api/auth/dev/login'),
          headers: const {'Content-Type': 'application/json'},
          body: jsonEncode({
            if (email.trim().isNotEmpty) 'email': email.trim(),
            if (displayName.trim().isNotEmpty)
              'display_name': displayName.trim(),
            if (subject.trim().isNotEmpty) 'subject': subject.trim(),
          }),
        )
        .timeout(const Duration(seconds: 8));
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return RuntimeAuthLoginResult.fromJson(_jsonMap(jsonDecode(response.body)));
  }

  Future<RuntimeAuthExchangeResult> exchangeClerkToken(String token) async {
    final response = await _client
        .post(
          _uri('/api/auth/clerk/exchange'),
          headers: const {'Content-Type': 'application/json'},
          body: jsonEncode({'token': token.trim()}),
        )
        .timeout(const Duration(seconds: 8));
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return RuntimeAuthExchangeResult.fromJson(
        _jsonMap(jsonDecode(response.body)));
  }

  Future<void> logoutRuntimeAuth() async {
    final response = await _client
        .post(_uri('/api/auth/logout'))
        .timeout(const Duration(seconds: 8));
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
  }

  TasteCodeApi withRuntimeAuthToken(String token) {
    return TasteCodeApi(
      baseUrl: baseUrl,
      pairingToken: pairingToken,
      runtimeAuthToken: token.trim(),
      streamClientFactory: _streamClientFactory,
    );
  }

  Future<RuntimeWorkspaceList> fetchWorkspaces() async {
    final response = await _client.get(_uri('/api/workspaces'));
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return RuntimeWorkspaceList.fromJson(_jsonMap(jsonDecode(response.body)));
  }

  Future<RuntimeWorkspaceList> addWorkspace({
    required String name,
    required String path,
  }) async {
    final response = await _client.post(
      _uri('/api/workspaces'),
      headers: {'Content-Type': 'application/json'},
      body: jsonEncode({'name': name.trim(), 'path': path.trim()}),
    );
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return RuntimeWorkspaceList.fromJson(_jsonMap(jsonDecode(response.body)));
  }

  Future<RuntimeWorkspaceList> removeWorkspace({
    required String path,
  }) async {
    final request = http.Request('DELETE', _uri('/api/workspaces'))
      ..headers['Content-Type'] = 'application/json'
      ..body = jsonEncode({'path': path.trim()});
    final streamedResponse = await _client.send(request);
    final response = await http.Response.fromStream(streamedResponse);
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return RuntimeWorkspaceList.fromJson(_jsonMap(jsonDecode(response.body)));
  }

  Future<VoiceTranscription> transcribeVoiceFile(
    XFile file, {
    String language = 'auto',
  }) async {
    final request = http.MultipartRequest(
      'POST',
      _uri('/api/voice/transcribe'),
    );
    request.fields['language'] =
        language.trim().isEmpty ? 'auto' : language.trim();
    final bytes = await file.readAsBytes();
    request.files.add(http.MultipartFile.fromBytes(
      'file',
      bytes,
      filename: file.name.isEmpty ? 'speech.webm' : file.name,
    ));
    final streamed = await _client.send(request).timeout(
          const Duration(minutes: 3),
        );
    final response = await http.Response.fromStream(streamed);
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return VoiceTranscription.fromJson(_jsonMap(jsonDecode(response.body)));
  }

  Future<RuntimeSession> fetchSession() async {
    final response =
        await _client.get(_uri('/api/session')).timeout(_shortRequestTimeout);
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return RuntimeSession.fromJson(_jsonMap(jsonDecode(response.body)));
  }

  Future<RuntimePairing> fetchPairing() async {
    final response = await _client
        .get(_uri('/api/pairing'))
        .timeout(const Duration(seconds: 8));
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return RuntimePairing.fromJson(_jsonMap(jsonDecode(response.body)));
  }

  Future<RuntimePairing> verifyPairing(String code) async {
    final response = await _client
        .post(
          _uri('/api/pairing/verify'),
          headers: {'Content-Type': 'application/json'},
          body: jsonEncode({'code': code.trim()}),
        )
        .timeout(const Duration(seconds: 8));
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return RuntimePairing.fromJson(_jsonMap(jsonDecode(response.body)));
  }

  Future<MobilePushStatus> fetchMobilePushStatus() async {
    final response = await _client
        .get(_uri('/api/mobile/push/status'))
        .timeout(const Duration(seconds: 8));
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return MobilePushStatus.fromJson(_jsonMap(jsonDecode(response.body)));
  }

  Future<MobilePushStatus> registerMobilePushDevice(
    MobilePushRegistration registration,
  ) async {
    final response = await _client
        .post(
          _uri('/api/mobile/push/register'),
          headers: {'Content-Type': 'application/json'},
          body: jsonEncode(registration.toJson()),
        )
        .timeout(const Duration(seconds: 8));
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return MobilePushStatus.fromJson(_jsonMap(jsonDecode(response.body)));
  }

  Future<List<RuntimeProviderChoice>> fetchProviders() async {
    final response = await _client.get(_uri('/api/providers'));
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    final body = _jsonMap(jsonDecode(response.body));
    return _list(body['providers'])
        .map((item) => RuntimeProviderChoice.fromJson(_jsonMap(item)))
        .toList();
  }

  Future<List<String>> fetchProviderModels() async {
    final response = await _client.get(_uri('/api/providers/models'));
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    final body = _jsonMap(jsonDecode(response.body));
    final error = _string(body['error']);
    if (error.trim().isNotEmpty) {
      throw TasteCodeApiException(response.statusCode, error);
    }
    return _list(body['models'])
        .map((item) => _string(item))
        .where((model) => model.trim().isNotEmpty)
        .toList();
  }

  Future<List<String>> fetchProviderModelsForConfig(
    RuntimeProviderModelFetchRequest request,
  ) async {
    final response = await _client
        .post(
          _uri('/api/providers/models'),
          headers: {'Content-Type': 'application/json'},
          body: jsonEncode(request.toJson()),
        )
        .timeout(const Duration(seconds: 12));
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    final body = _jsonMap(jsonDecode(response.body));
    final error = _string(body['error']);
    if (error.trim().isNotEmpty) {
      throw TasteCodeApiException(response.statusCode, error);
    }
    return _list(body['models'])
        .map((item) => _string(item))
        .where((model) => model.trim().isNotEmpty)
        .toList();
  }

  Future<RuntimeProviderState> switchProvider(
    String id, {
    String? model,
    String? baseUrl,
  }) async {
    final body = <String, String>{'id': id.trim()};
    final trimmedModel = model?.trim() ?? '';
    if (trimmedModel.isNotEmpty) {
      body['model'] = trimmedModel;
    }
    final trimmedBaseUrl = baseUrl?.trim() ?? '';
    if (trimmedBaseUrl.isNotEmpty) {
      body['baseUrl'] = trimmedBaseUrl;
    }
    final response = await _client.post(
      _uri('/api/providers/switch'),
      headers: {'Content-Type': 'application/json'},
      body: jsonEncode(body),
    );
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return RuntimeProviderState.fromJson(_jsonMap(jsonDecode(response.body)));
  }

  Future<RuntimeProviderAuthResult> reauthorizeCodexOAuth() async {
    final response = await _client.post(
      _uri('/api/providers/codex/oauth/login'),
      headers: {'Content-Type': 'application/json'},
    );
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return RuntimeProviderAuthResult.fromJson(
      _jsonMap(jsonDecode(response.body)),
    );
  }

  Future<FileEntry> fetchFiles({int depth = 3, String? cwd}) async {
    final response = await _client
        .get(_uri(_withWorkspaceQuery('/api/files?depth=$depth', cwd)));
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    final body = _jsonMap(jsonDecode(response.body));
    return FileEntry.fromJson(_jsonMap(body['root']));
  }

  Future<String> fetchFileContent(String path, {String? cwd}) async {
    final response = await _client.get(_uri(_withQuery('/api/file', {
      'path': path,
      if ((cwd?.trim() ?? '').isNotEmpty) 'workspaceRoot': cwd!.trim(),
    })));
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    final body = _jsonMap(jsonDecode(response.body));
    return _string(body['content']);
  }

  Future<String> openWorkspaceFile(
    String path, {
    String app = 'default',
    String? cwd,
  }) async {
    final response = await _client
        .post(
          _uri('/api/file/open'),
          headers: const {'Content-Type': 'application/json'},
          body: jsonEncode({
            'path': path,
            'app': app,
            if ((cwd?.trim() ?? '').isNotEmpty) 'workspaceRoot': cwd!.trim(),
          }),
        )
        .timeout(const Duration(seconds: 8));
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    final body = _jsonMap(jsonDecode(response.body));
    final message = _string(body['message']);
    return message.isEmpty ? 'Opened file' : message;
  }

  Future<List<ProjectChatHistoryItem>> fetchProjectChatHistory(
      {String? cwd}) async {
    final response =
        await _client.get(_uri(_withWorkspaceQuery('/api/chat-history', cwd)));
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    final body = _jsonMap(jsonDecode(response.body));
    return dedupeProjectChatHistory(
      _list(body['history'])
          .map((item) => ProjectChatHistoryItem.fromJson(_jsonMap(item))),
    );
  }

  Future<ProjectChatConversation> fetchProjectChatConversation(
    String chatId, {
    String? cwd,
  }) async {
    final trimmedChatId = chatId.trim();
    if (trimmedChatId.isEmpty) {
      throw TasteCodeApiException(400, 'chat id is required');
    }
    final response = await _client.get(_uri(_withWorkspaceQuery(
        '/api/chat-history/${Uri.encodeComponent(trimmedChatId)}', cwd)));
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return ProjectChatConversation.fromJson(
        _jsonMap(jsonDecode(response.body)));
  }

  Future<ChatHistoryMutationResult> archiveProjectChatHistory(
    String chatId, {
    String? cwd,
  }) async {
    final response = await _client.post(
      _uri(_withWorkspaceQuery(
          '/api/chat-history/${Uri.encodeComponent(chatId)}', cwd)),
      headers: const {'Content-Type': 'application/json'},
      body: jsonEncode({'action': 'archive'}),
    );
    if ((response.statusCode == 400 || response.statusCode == 405) &&
        (cwd?.trim().isNotEmpty ?? false)) {
      final archived = await archiveLocalProjectChatHistoryFiles(
        workspacePath: cwd!,
        chatId: chatId,
      );
      return ChatHistoryMutationResult(archived: archived);
    }
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return ChatHistoryMutationResult.fromJson(
        _jsonMap(jsonDecode(response.body)));
  }

  Future<ChatHistoryMutationResult> archiveAllProjectChatHistory({
    String? cwd,
  }) async {
    final response = await _client.post(
      _uri(_withWorkspaceQuery('/api/chat-history', cwd)),
      headers: const {'Content-Type': 'application/json'},
      body: jsonEncode({'action': 'archive'}),
    );
    if ((response.statusCode == 400 || response.statusCode == 405) &&
        (cwd?.trim().isNotEmpty ?? false)) {
      final archived =
          await archiveLocalProjectChatHistoryFiles(workspacePath: cwd!);
      return ChatHistoryMutationResult(archived: archived);
    }
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return ChatHistoryMutationResult.fromJson(
        _jsonMap(jsonDecode(response.body)));
  }

  Future<List<TodoListItem>> fetchTodos({String? chatId, String? cwd}) async {
    final params = <String, String>{};
    if (chatId != null && chatId.trim().isNotEmpty) {
      params['chatId'] = chatId.trim();
    }
    if (cwd != null && cwd.trim().isNotEmpty) {
      params['workspaceRoot'] = cwd.trim();
    }
    final response = await _client.get(_uri(_withQuery('/api/todos', params)));
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    final body = _jsonMap(jsonDecode(response.body));
    return _list(body['todos'])
        .map((item) => TodoListItem.fromJson(_jsonMap(item)))
        .where((todo) => todo.content.trim().isNotEmpty)
        .toList();
  }

  Future<List<PluginSummaryItem>> fetchPlugins() async {
    final response = await _client.get(_uri('/api/plugins'));
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    final body = _jsonMap(jsonDecode(response.body));
    return _list(body['plugins'])
        .map((item) => PluginSummaryItem.fromJson(_jsonMap(item)))
        .toList();
  }

  Future<List<SkillCatalogEntry>> fetchSkills({String? cwd}) async {
    final response = await _client.get(
      _uri(_withWorkspaceQuery('/api/skills', cwd)),
    );
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    final body = _jsonMap(jsonDecode(response.body));
    return _list(body['skills'])
        .map((item) => SkillCatalogEntry.fromJson(_jsonMap(item)))
        .toList();
  }

  Future<SkillDetail> fetchSkill(String id, {String? cwd}) async {
    final response = await _client.get(
      _uri(_withWorkspaceQuery('/api/skills/${Uri.encodeComponent(id)}', cwd)),
    );
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    final body = _jsonMap(jsonDecode(response.body));
    return SkillDetail.fromJson(_jsonMap(body['skill']));
  }

  Future<SkillCatalogEntry> createSkill({
    required String name,
    required String markdown,
    String description = '',
    String? cwd,
  }) async {
    final response = await _client.post(
      _uri(_withWorkspaceQuery('/api/skills', cwd)),
      headers: {'Content-Type': 'application/json'},
      body: jsonEncode({
        'name': name,
        'description': description,
        'markdown': markdown,
      }),
    );
    if (response.statusCode != 201) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    final body = _jsonMap(jsonDecode(response.body));
    return SkillCatalogEntry.fromJson(_jsonMap(body['skill']));
  }

  Future<SkillDetail> updateSkill({
    required String id,
    required String markdown,
    String? cwd,
  }) async {
    final response = await _client.put(
      _uri(_withWorkspaceQuery('/api/skills/${Uri.encodeComponent(id)}', cwd)),
      headers: {'Content-Type': 'application/json'},
      body: jsonEncode({'markdown': markdown}),
    );
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    final body = _jsonMap(jsonDecode(response.body));
    return SkillDetail.fromJson(_jsonMap(body['skill']));
  }

  Future<void> deleteSkill(String id, {String? cwd}) async {
    final response = await _client.delete(
      _uri(_withWorkspaceQuery('/api/skills/${Uri.encodeComponent(id)}', cwd)),
    );
    if (response.statusCode != 204) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
  }

  Future<SkillCatalogEntry> copySkill({
    required String id,
    String name = '',
    String? cwd,
  }) async {
    final response = await _client.post(
      _uri(
        _withWorkspaceQuery('/api/skills/${Uri.encodeComponent(id)}/copy', cwd),
      ),
      headers: {'Content-Type': 'application/json'},
      body: jsonEncode({'name': name}),
    );
    if (response.statusCode != 201) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    final body = _jsonMap(jsonDecode(response.body));
    return SkillCatalogEntry.fromJson(_jsonMap(body['skill']));
  }

  Future<SkillDoctorResult> fetchSkillDoctor({String? cwd}) async {
    final response = await _client.get(
      _uri(_withWorkspaceQuery('/api/skills/doctor', cwd)),
    );
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    final body = _jsonMap(jsonDecode(response.body));
    return SkillDoctorResult.fromJson(_jsonMap(body['doctor']));
  }

  Future<SkillMarketplaceCatalog> fetchSkillMarketplaceCatalog({
    required String repository,
    String ref = '',
    String? cwd,
  }) async {
    final response = await _client.post(
      _uri(_withWorkspaceQuery('/api/skills/marketplace/catalog', cwd)),
      headers: {'Content-Type': 'application/json'},
      body: jsonEncode({
        'repository': repository,
        if (ref.trim().isNotEmpty) 'ref': ref.trim(),
      }),
    );
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    final body = _jsonMap(jsonDecode(response.body));
    return SkillMarketplaceCatalog.fromJson(_jsonMap(body['catalog']));
  }

  Future<SkillMarketplaceInstallResult> installSkillMarketplaceSkills({
    required String repository,
    required List<String> skills,
    String ref = '',
    bool force = false,
    String? cwd,
  }) async {
    final response = await _client.post(
      _uri(_withWorkspaceQuery('/api/skills/marketplace/install', cwd)),
      headers: {'Content-Type': 'application/json'},
      body: jsonEncode({
        'repository': repository,
        'skills': skills,
        if (ref.trim().isNotEmpty) 'ref': ref.trim(),
        if (force) 'force': true,
      }),
    );
    if (response.statusCode != 201) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    final body = _jsonMap(jsonDecode(response.body));
    return SkillMarketplaceInstallResult.fromJson(_jsonMap(body['result']));
  }

  Future<List<PluginSummaryItem>> setPluginEnabled(
    String id,
    bool enabled,
  ) async {
    final response = await _client.post(
      _uri('/api/plugins/${Uri.encodeComponent(id)}/enabled'),
      headers: {'Content-Type': 'application/json'},
      body: jsonEncode({'enabled': enabled}),
    );
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    final body = _jsonMap(jsonDecode(response.body));
    return _list(body['plugins'])
        .map((item) => PluginSummaryItem.fromJson(_jsonMap(item)))
        .toList();
  }

  Future<PluginMcpGuideResult> createPluginMcpGuide(
    PluginMcpGuideRequest request,
  ) async {
    final response = await _client.post(
      _uri('/api/plugins/mcp-guide'),
      headers: {'Content-Type': 'application/json'},
      body: jsonEncode(request.toJson()),
    );
    if (response.statusCode != 201) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return PluginMcpGuideResult.fromJson(_jsonMap(jsonDecode(response.body)));
  }

  Future<PluginMcpStatus> fetchPluginMcpStatus(String pluginId) async {
    final response = await _client.get(
      _uri('/api/plugins/${Uri.encodeComponent(pluginId)}/mcp'),
    );
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return PluginMcpStatus.fromJson(_jsonMap(jsonDecode(response.body)));
  }

  Future<PluginMcpStatus> setPluginMcpSecret({
    required String pluginId,
    required String serverName,
    required String key,
    required String value,
  }) async {
    final response = await _client.post(
      _uri(
        '/api/plugins/${Uri.encodeComponent(pluginId)}/mcp/${Uri.encodeComponent(serverName)}/secret',
      ),
      headers: {'Content-Type': 'application/json'},
      body: jsonEncode({'key': key, 'value': value}),
    );
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return PluginMcpStatus.fromJson(_jsonMap(jsonDecode(response.body)));
  }

  Future<PluginMcpStatus> retryPluginMcp(String pluginId) async {
    final response = await _client.post(
      _uri('/api/plugins/${Uri.encodeComponent(pluginId)}/mcp/retry'),
    );
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return PluginMcpStatus.fromJson(_jsonMap(jsonDecode(response.body)));
  }

  Future<PluginMcpOAuthBeginResult> beginPluginMcpOAuth({
    required String pluginId,
    required String serverName,
  }) async {
    final response = await _client.post(
      _uri(
        '/api/plugins/${Uri.encodeComponent(pluginId)}/mcp/${Uri.encodeComponent(serverName)}/oauth',
      ),
    );
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return PluginMcpOAuthBeginResult.fromJson(
      _jsonMap(jsonDecode(response.body)),
    );
  }

  Future<McpProvidersResponse> fetchMcpProviders() async {
    final response = await _client.get(_uri('/api/mcp/providers'));
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return McpProvidersResponse.fromJson(_jsonMap(jsonDecode(response.body)));
  }

  Future<McpDoctorResponse> fetchMcpDoctor() async {
    final response = await _client.get(_uri('/api/mcp/doctor'));
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return McpDoctorResponse.fromJson(_jsonMap(jsonDecode(response.body)));
  }

  Future<McpProviderDetailResponse> fetchMcpProvider(String id) async {
    final response = await _client.get(
      _uri('/api/mcp/providers/${Uri.encodeComponent(id)}'),
    );
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return McpProviderDetailResponse.fromJson(
      _jsonMap(jsonDecode(response.body)),
    );
  }

  Future<McpMarketplaceCatalog> fetchMcpProviderCatalog(
      {String url = ''}) async {
    final path = url.trim().isEmpty
        ? '/api/mcp/providers/catalog'
        : '/api/mcp/providers/catalog?url=${Uri.encodeQueryComponent(url.trim())}';
    final response = await _client.get(_uri(path));
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return McpMarketplaceCatalog.fromJson(_jsonMap(jsonDecode(response.body)));
  }

  Future<McpProvidersResponse> setMcpProviderEnabled(
    String id,
    bool enabled,
  ) async {
    final response = await _client.post(
      _uri('/api/mcp/providers/${Uri.encodeComponent(id)}/enabled'),
      headers: {'Content-Type': 'application/json'},
      body: jsonEncode({'enabled': enabled}),
    );
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return McpProvidersResponse.fromJson(_jsonMap(jsonDecode(response.body)));
  }

  Future<McpProvidersResponse> setMcpProviderApprovalPolicy(
    String id,
    String approvalPolicy,
  ) async {
    final response = await _client.post(
      _uri('/api/mcp/providers/${Uri.encodeComponent(id)}/approval'),
      headers: {'Content-Type': 'application/json'},
      body: jsonEncode({'approvalPolicy': approvalPolicy}),
    );
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return McpProvidersResponse.fromJson(_jsonMap(jsonDecode(response.body)));
  }

  Future<McpProvidersResponse> setMcpProviderSecret({
    required String id,
    required String key,
    required String value,
  }) async {
    final response = await _client.post(
      _uri('/api/mcp/providers/${Uri.encodeComponent(id)}/secret'),
      headers: {'Content-Type': 'application/json'},
      body: jsonEncode({'key': key, 'value': value}),
    );
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return McpProvidersResponse.fromJson(_jsonMap(jsonDecode(response.body)));
  }

  Future<McpProvidersResponse> retryMcpProvider(String id) async {
    final response = await _client.post(
      _uri('/api/mcp/providers/${Uri.encodeComponent(id)}/retry'),
    );
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return McpProvidersResponse.fromJson(_jsonMap(jsonDecode(response.body)));
  }

  Future<PluginMcpOAuthBeginResult> beginMcpProviderOAuth(String id) async {
    final response = await _client.post(
      _uri('/api/mcp/providers/${Uri.encodeComponent(id)}/oauth'),
    );
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return PluginMcpOAuthBeginResult.fromJson(
      _jsonMap(jsonDecode(response.body)),
    );
  }

  Future<McpProviderInstallTemplateResponse> installMcpProviderTemplate(
    McpProviderInstallTemplateRequest request,
  ) async {
    final response = await _client.post(
      _uri('/api/mcp/providers/install-template'),
      headers: {'Content-Type': 'application/json'},
      body: jsonEncode(request.toJson()),
    );
    if (response.statusCode != 200 && response.statusCode != 201) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return McpProviderInstallTemplateResponse.fromJson(
      _jsonMap(jsonDecode(response.body)),
    );
  }

  Future<McpProviderInstallCustomResponse> installMcpProviderCustom(
    McpProviderInstallCustomRequest request,
  ) async {
    final response = await _client.post(
      _uri('/api/mcp/providers/install-custom'),
      headers: {'Content-Type': 'application/json'},
      body: jsonEncode(request.toJson()),
    );
    if (response.statusCode != 200 && response.statusCode != 201) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return McpProviderInstallCustomResponse.fromJson(
      _jsonMap(jsonDecode(response.body)),
    );
  }

  Future<McpProviderInstallDeepLinkResponse> previewMcpProviderDeepLink(
    String link,
  ) async {
    final response = await _client.post(
      _uri('/api/mcp/providers/install-deeplink'),
      headers: {'Content-Type': 'application/json'},
      body: jsonEncode({'link': link}),
    );
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return McpProviderInstallDeepLinkResponse.fromJson(
      _jsonMap(jsonDecode(response.body)),
    );
  }

  Future<RuntimeDiff> fetchDiff({String? cwd}) async {
    final response =
        await _client.get(_uri(_withWorkspaceQuery('/api/diff', cwd)));
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return RuntimeDiff.fromJson(_jsonMap(jsonDecode(response.body)));
  }

  Future<RuntimeGitStatus> fetchGitStatus({
    String? fallbackCwd,
    String? cwd,
  }) async {
    final response =
        await _client.get(_uri(_withWorkspaceQuery('/api/git/status', cwd)));
    if (response.statusCode == 404 && fallbackCwd != null) {
      return fetchGitStatusViaRuntimeTerminal(fallbackCwd);
    }
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return RuntimeGitStatus.fromJson(_jsonMap(jsonDecode(response.body)));
  }

  Future<RuntimeGitStatus> checkoutGitBranch(
    String branch, {
    String? fallbackCwd,
    String? cwd,
  }) async {
    final response = await _client.post(
      _uri(_withWorkspaceQuery('/api/git/checkout', cwd)),
      headers: {'Content-Type': 'application/json'},
      body: jsonEncode({'branch': branch}),
    );
    if (response.statusCode == 404 && fallbackCwd != null) {
      await checkoutGitBranchWithRunner(
        fallbackCwd,
        branch,
        runGit: runGitViaRuntimeTerminal,
      );
      return fetchGitStatusViaRuntimeTerminal(fallbackCwd);
    }
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return RuntimeGitStatus.fromJson(_jsonMap(jsonDecode(response.body)));
  }

  Future<RuntimeGitActionResult> runGitAction(
    RuntimeGitAction action, {
    String? message,
    String? tag,
    String? target,
    String? fallbackCwd,
    String? cwd,
  }) async {
    final body = <String, String>{'action': action.apiValue};
    final trimmedMessage = message?.trim() ?? '';
    if (trimmedMessage.isNotEmpty) {
      body['message'] = trimmedMessage;
    }
    final trimmedTag = tag?.trim() ?? '';
    if (trimmedTag.isNotEmpty) {
      body['tag'] = trimmedTag;
    }
    final trimmedTarget = target?.trim() ?? '';
    if (trimmedTarget.isNotEmpty) {
      body['target'] = trimmedTarget;
    }
    final response = await _client.post(
      _uri(_withWorkspaceQuery('/api/git/action', cwd)),
      headers: {'Content-Type': 'application/json'},
      body: jsonEncode(body),
    );
    if (response.statusCode == 404 && fallbackCwd != null) {
      return runGitActionViaRuntimeTerminal(
        fallbackCwd,
        action,
        message: message,
        tag: tag,
        target: target,
      );
    }
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return RuntimeGitActionResult.fromJson(_jsonMap(jsonDecode(response.body)));
  }

  Future<RuntimeGitActionResult> applyGitPatch(
    String patch, {
    required bool reverse,
    String? fallbackCwd,
    String? cwd,
  }) async {
    final effectivePatch = gitPatchForApply(patch);
    if (effectivePatch.trim().isEmpty) {
      throw TasteCodeApiException(
        400,
        'No reversible patch is available for the latest turn.',
      );
    }
    final response = await _client.post(
      _uri(_withWorkspaceQuery('/api/git/apply-patch', cwd)),
      headers: {'Content-Type': 'application/json'},
      body: jsonEncode({'patch': effectivePatch, 'reverse': reverse}),
    );
    if (response.statusCode == 404 && fallbackCwd != null) {
      return applyGitPatchViaRuntimeTerminal(
        fallbackCwd,
        effectivePatch,
        reverse: reverse,
      );
    }
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return RuntimeGitActionResult.fromJson(_jsonMap(jsonDecode(response.body)));
  }

  Future<List<GitReviewComment>> addGitReviewComment(
    GitReviewCommentDraft draft, {
    String? fallbackCwd,
    String? cwd,
  }) async {
    final response = await _client.post(
      _uri(_withWorkspaceQuery('/api/git/comments', cwd)),
      headers: {'Content-Type': 'application/json'},
      body: jsonEncode(draft.toJson()),
    );
    if (response.statusCode == 404 && fallbackCwd != null) {
      return appendGitReviewCommentViaRuntimeTerminal(fallbackCwd, draft);
    }
    if (response.statusCode != 201) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    final body = _jsonMap(jsonDecode(response.body));
    return _list(body['comments'])
        .map((item) => GitReviewComment.fromJson(_jsonMap(item)))
        .toList();
  }

  Future<RuntimeGitStatus> fetchGitStatusViaRuntimeTerminal(String cwd) {
    return loadGitStatusWithRunner(
      cwd,
      runGit: runGitViaRuntimeTerminal,
      readComments: readGitReviewCommentsViaRuntimeTerminal,
    );
  }

  Future<String> runGitViaRuntimeTerminal(
    String cwd,
    List<String> args,
  ) async {
    return runShellViaRuntimeTerminal(
      cwd,
      'git ${args.map(shellQuote).join(' ')}',
    );
  }

  Future<String> runShellViaRuntimeTerminal(String cwd, String command) async {
    final terminalId = await _gitFallbackTerminal(cwd);
    final event = await runTerminalCommand(terminalId, command);
    if (event.exitCode != 0) {
      final error = event.error.trim().isNotEmpty
          ? event.error.trim()
          : event.output.trim();
      throw Exception(
          error.isEmpty ? 'command failed with exit ${event.exitCode}' : error);
    }
    return event.output;
  }

  Future<String> _gitFallbackTerminal(String cwd) async {
    final normalizedCWD = normalizeWorkspacePath(cwd);
    final existing = _gitFallbackTerminalId;
    if (existing != null &&
        existing.trim().isNotEmpty &&
        sameWorkspacePath(_gitFallbackTerminalCWD, normalizedCWD)) {
      return existing;
    }
    final terminal = await createTerminal(name: 'Git workspace', cwd: cwd);
    _gitFallbackTerminalId = terminal.id;
    _gitFallbackTerminalCWD = normalizedCWD;
    return terminal.id;
  }

  Future<RuntimeGitActionResult> runGitActionViaRuntimeTerminal(
    String cwd,
    RuntimeGitAction action, {
    String? message,
    String? tag,
    String? target,
  }) async {
    final root = (await runGitViaRuntimeTerminal(
      cwd,
      ['rev-parse', '--show-toplevel'],
    ))
        .trim();
    var output = '';
    var resolvedMessage = message?.trim() ?? '';
    switch (action) {
      case RuntimeGitAction.commit:
        final status = await runGitViaRuntimeTerminal(
          root,
          ['status', '--porcelain=v1'],
        );
        if (status.trim().isEmpty) {
          output = 'Working tree clean';
        } else {
          resolvedMessage = resolvedMessage.isEmpty
              ? await generateGitCommitMessageWithRunner(
                  root,
                  runGit: runGitViaRuntimeTerminal,
                )
              : resolvedMessage;
          await runGitViaRuntimeTerminal(root, ['add', '-A']);
          output = await runGitViaRuntimeTerminal(
            root,
            ['commit', '-m', resolvedMessage],
          );
        }
        break;
      case RuntimeGitAction.push:
        final branch = (await runGitViaRuntimeTerminal(
          root,
          ['branch', '--show-current'],
        ))
            .trim();
        if (branch.isEmpty) {
          throw Exception('cannot push detached HEAD');
        }
        final upstream = await gitOptionalWithRunner(
          root,
          ['rev-parse', '--abbrev-ref', '--symbolic-full-name', '@{upstream}'],
          runGit: runGitViaRuntimeTerminal,
        );
        final args = <String>['push'];
        if (upstream.trim().isEmpty) {
          args.addAll(['-u', 'origin', branch]);
        }
        output = await runGitViaRuntimeTerminal(root, args);
        break;
      case RuntimeGitAction.mergeDefault:
        final mergeTarget = (target?.trim().isNotEmpty ?? false)
            ? target!.trim()
            : await defaultGitMergeTargetWithRunner(
                root,
                runGit: runGitViaRuntimeTerminal,
              );
        if (mergeTarget.isEmpty) {
          throw Exception('default branch not found');
        }
        try {
          await runGitViaRuntimeTerminal(root, ['fetch', '--all', '--prune']);
        } catch (_) {}
        output = await runGitViaRuntimeTerminal(
          root,
          ['merge', '--no-edit', mergeTarget],
        );
        break;
      case RuntimeGitAction.createTag:
        final tagName = (tag?.trim().isNotEmpty ?? false)
            ? tag!.trim()
            : defaultGitTagName();
        resolvedMessage =
            resolvedMessage.isEmpty ? 'Release $tagName' : resolvedMessage;
        output = await runGitViaRuntimeTerminal(
          root,
          ['tag', '-a', tagName, '-m', resolvedMessage],
        );
        break;
    }
    final status = await fetchGitStatusViaRuntimeTerminal(root);
    return RuntimeGitActionResult(
      action: action.apiValue,
      message: resolvedMessage,
      output: output,
      status: status,
    );
  }

  Future<RuntimeGitActionResult> applyGitPatchViaRuntimeTerminal(
    String cwd,
    String patch, {
    required bool reverse,
  }) async {
    final effectivePatch = gitPatchForApply(patch);
    if (effectivePatch.trim().isEmpty) {
      throw TasteCodeApiException(
        400,
        'No reversible patch is available for the latest turn.',
      );
    }
    final root = (await runGitViaRuntimeTerminal(
      cwd,
      ['rev-parse', '--show-toplevel'],
    ))
        .trim();
    final delimiter = heredocDelimiterForPatch(effectivePatch);
    final applyArgs = reverse
        ? 'git apply --whitespace=nowarn --reverse "\$patch_file"'
        : 'git apply --whitespace=nowarn "\$patch_file"';
    final script = [
      r'patch_file=$(mktemp "${TMPDIR:-/tmp}/tastecode-turn-patch.XXXXXX")',
      'cat > "\$patch_file" <<\'$delimiter\'',
      effectivePatch.trimRight(),
      delimiter,
      applyArgs,
      'status=\$?',
      'rm -f "\$patch_file"',
      'exit "\$status"',
    ].join('\n');
    final output = await runShellViaRuntimeTerminal(root, script);
    final status = await fetchGitStatusViaRuntimeTerminal(root);
    return RuntimeGitActionResult(
      action: reverse ? 'undo_turn' : 'reapply_turn',
      message: reverse
          ? 'Latest turn changes undone'
          : 'Latest turn changes reapplied',
      output: output,
      status: status,
    );
  }

  Future<List<GitReviewComment>> readGitReviewCommentsViaRuntimeTerminal(
    String cwd,
  ) async {
    final path = localGitReviewCommentsPath(cwd);
    final raw = await runShellViaRuntimeTerminal(
      cwd,
      'test -f ${shellQuote(path)} && cat ${shellQuote(path)} || true',
    );
    return parseGitReviewCommentsRaw(raw);
  }

  Future<List<GitReviewComment>> appendGitReviewCommentViaRuntimeTerminal(
    String cwd,
    GitReviewCommentDraft draft,
  ) async {
    final root = (await runGitViaRuntimeTerminal(
      cwd,
      ['rev-parse', '--show-toplevel'],
    ))
        .trim();
    final now = DateTime.now().toUtc();
    final comment = GitReviewComment(
      id: 'comment-${now.microsecondsSinceEpoch}',
      file: draft.file.trim(),
      line: draft.line < 0 ? 0 : draft.line,
      body: draft.body.trim(),
      author: 'local',
      state: 'open',
      createdAt: now.toIso8601String(),
    );
    final script = [
      'import json, os, sys',
      'path = sys.argv[1]',
      'comment = json.loads(sys.argv[2])',
      'try:',
      '    data = json.load(open(path))',
      'except Exception:',
      '    data = []',
      'if isinstance(data, dict):',
      '    data = data.get("comments", [])',
      'if not isinstance(data, list):',
      '    data = []',
      'data.insert(0, comment)',
      'os.makedirs(os.path.dirname(path), exist_ok=True)',
      'open(path, "w").write(json.dumps(data, indent=2) + "\\n")',
      'print(json.dumps(data))',
    ].join('\n');
    final raw = await runShellViaRuntimeTerminal(
      root,
      [
        'python3',
        '-c',
        shellQuote(script),
        shellQuote(localGitReviewCommentsPath(root)),
        shellQuote(jsonEncode(gitReviewCommentToJson(comment))),
      ].join(' '),
    );
    return parseGitReviewCommentsRaw(raw);
  }

  Future<RuntimeLogSnapshot> fetchLogs({
    int limit = 600,
    String? chatId,
    String? cwd,
  }) async {
    final response = await _client.get(_uri(_withQuery('/api/logs', {
      'limit': '$limit',
      if ((chatId?.trim() ?? '').isNotEmpty) 'chatId': chatId!.trim(),
      if ((cwd?.trim() ?? '').isNotEmpty) 'workspaceRoot': cwd!.trim(),
    })));
    if (response.statusCode == 404) {
      return RuntimeLogSnapshot.endpointUnavailable();
    }
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return RuntimeLogSnapshot.fromJson(_jsonMap(jsonDecode(response.body)));
  }

  Future<List<RuntimeTerminal>> fetchTerminals() async {
    final response = await _client.get(_uri('/api/terminals'));
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    final body = _jsonMap(jsonDecode(response.body));
    return _list(body['terminals'])
        .map((item) => RuntimeTerminal.fromJson(_jsonMap(item)))
        .toList();
  }

  Future<RuntimeTerminal> createTerminal({String? name, String? cwd}) async {
    final body = <String, String>{};
    final trimmedName = name?.trim() ?? '';
    if (trimmedName.isNotEmpty) {
      body['name'] = trimmedName;
    }
    final trimmedCWD = cwd?.trim() ?? '';
    if (trimmedCWD.isNotEmpty) {
      body['cwd'] = trimmedCWD;
    }
    final response = await _client.post(
      _uri('/api/terminals'),
      headers: {'Content-Type': 'application/json'},
      body: jsonEncode(body),
    );
    if (response.statusCode != 201) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return RuntimeTerminal.fromJson(_jsonMap(jsonDecode(response.body)));
  }

  Future<void> reportUIError({
    required String kind,
    required String message,
    String stack = '',
    String library = '',
    String context = '',
    String chatId = '',
    String route = '',
    String userAgent = '',
  }) async {
    final trimmedMessage = message.trim();
    if (trimmedMessage.isEmpty) {
      return;
    }
    try {
      await _client
          .post(
            _uri('/api/ui/errors'),
            headers: {'Content-Type': 'application/json'},
            body: jsonEncode({
              'kind': kind,
              'message': trimmedMessage,
              'stack': stack,
              'library': library,
              'context': context,
              'chatId': chatId,
              'route': route,
              'userAgent': userAgent,
              'timestamp': DateTime.now().toUtc().toIso8601String(),
            }),
          )
          .timeout(const Duration(seconds: 4));
    } catch (_) {
      // UI telemetry must never create another user-visible failure.
    }
  }

  Uri terminalWebSocketUri(String terminalId) {
    final uri = _uri('/api/terminals/${Uri.encodeComponent(terminalId)}/ws');
    return uri.replace(scheme: uri.scheme == 'https' ? 'wss' : 'ws');
  }

  Future<TerminalEvent> runTerminalCommand(
      String terminalId, String command) async {
    final response = await _client.post(
      _uri('/api/terminals/$terminalId/run'),
      headers: {'Content-Type': 'application/json'},
      body: jsonEncode({'command': command}),
    );
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return TerminalEvent.fromJson(_jsonMap(jsonDecode(response.body)));
  }

  Stream<RuntimeEvent> streamTurn(
    String input, {
    String? chatId,
    String? workspaceRoot,
    ChatModelRoute modelRoute = ChatModelRoute.empty,
    List<ChatAttachment> attachments = const [],
    bool resume = false,
    int afterSeq = 0,
  }) async* {
    final body = <String, Object>{
      'input': input,
      'dangerouslyDisableSandbox': true,
    };
    if (attachments.isNotEmpty) {
      body['attachments'] = [
        for (final attachment in attachments) attachment.toJson(),
      ];
    }
    if (modelRoute.isNotEmpty) {
      body['modelRoute'] = modelRoute.toJson();
    }
    if (resume) {
      body['resume'] = true;
    }
    if (afterSeq > 0) {
      body['afterSeq'] = afterSeq;
    }
    final trimmedChatId = chatId?.trim() ?? '';
    if (trimmedChatId.isNotEmpty) {
      body['chatId'] = trimmedChatId;
    }
    final trimmedWorkspace = workspaceRoot?.trim() ?? '';
    if (trimmedWorkspace.isNotEmpty) {
      body['workspaceRoot'] = trimmedWorkspace;
    }
    final request = http.Request('POST', _uri('/api/turn'))
      ..headers['Content-Type'] = 'application/json'
      ..body = jsonEncode(body);
    final streamClient = _streamClientFactory();
    try {
      final response = await streamClient.send(request);
      if (response.statusCode != 200) {
        final body = await response.stream.bytesToString();
        throw TasteCodeApiException(response.statusCode, body);
      }
      await for (final line in response.stream
          .transform(utf8.decoder)
          .transform(const LineSplitter())) {
        final trimmed = line.trim();
        if (trimmed.isEmpty) {
          continue;
        }
        yield RuntimeEvent.fromJson(_jsonMap(jsonDecode(trimmed)));
      }
    } finally {
      streamClient.close();
    }
  }

  Stream<ProjectSuperpowerStreamEvent> streamProjectSuperpowerEvents(
      String projectId) async* {
    final client = _streamClientFactory();
    final request = http.Request(
      'GET',
      _uri(
        '/api/gateway/projects/${Uri.encodeComponent(projectId)}/superpower/events',
      ),
    );
    try {
      final response = await client.send(request);
      if (response.statusCode != 200) {
        throw TasteCodeApiException(
          response.statusCode,
          await response.stream.bytesToString(),
        );
      }
      var buffer = '';
      await for (final chunk in response.stream.transform(utf8.decoder)) {
        buffer += chunk;
        while (buffer.contains('\n\n')) {
          final index = buffer.indexOf('\n\n');
          final frame = buffer.substring(0, index);
          buffer = buffer.substring(index + 2);
          if (frame.trim().isEmpty) {
            continue;
          }
          yield ProjectSuperpowerStreamEvent.fromSseFrame(frame);
        }
      }
    } finally {
      client.close();
    }
  }

  Stream<ProjectSuperpowerState> streamProjectSuperpower(String projectId) {
    return streamProjectSuperpowerEvents(projectId)
        .where((event) => event.state != null)
        .map((event) => event.state!);
  }

  Stream<RuntimeEvent> streamWorkforceEvents({
    String? chatId,
    String? cwd,
  }) async* {
    final client = _streamClientFactory();
    final request = http.Request(
      'GET',
      _uri(_withQuery('/api/workforce/events', {
        if ((chatId?.trim() ?? '').isNotEmpty) 'chatId': chatId!.trim(),
        if ((cwd?.trim() ?? '').isNotEmpty) 'workspaceRoot': cwd!.trim(),
      })),
    );
    try {
      final response = await client.send(request);
      if (response.statusCode != 200) {
        throw TasteCodeApiException(
          response.statusCode,
          await response.stream.bytesToString(),
        );
      }
      var buffer = '';
      await for (final chunk in response.stream.transform(utf8.decoder)) {
        buffer += chunk;
        while (buffer.contains('\n\n')) {
          final index = buffer.indexOf('\n\n');
          final frame = buffer.substring(0, index);
          buffer = buffer.substring(index + 2);
          if (frame.trim().isEmpty) {
            continue;
          }
          yield RuntimeEvent.fromSseFrame(frame);
        }
      }
    } finally {
      client.close();
    }
  }

  Future<RuntimeWorkforce> fetchWorkforce({String? cwd}) async {
    final response = await _client.get(_uri(_withQuery('/api/workforce', {
      if ((cwd?.trim() ?? '').isNotEmpty) 'workspaceRoot': cwd!.trim(),
    })));
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return RuntimeWorkforce.fromJson(_jsonMap(jsonDecode(response.body)));
  }

  Future<WorkforceLedgerPruneResponse> pruneWorkforceLedger(
    WorkforceLedgerPruneRequest request, {
    int snapshotLimit = 500,
  }) async {
    final response = await _client.post(
      _uri(_withQuery('/api/workforce/ledger/prune', {
        if (snapshotLimit > 0) 'limit': '$snapshotLimit',
      })),
      headers: {'Content-Type': 'application/json'},
      body: jsonEncode(request.toJson()),
    );
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return WorkforceLedgerPruneResponse.fromJson(
      _jsonMap(jsonDecode(response.body)),
    );
  }

  Future<RuntimeWorkforce> fetchWorkforceSnapshot({
    String? cwd,
    String? teamId,
    String? agentId,
    int limit = 500,
  }) async {
    final response =
        await _client.get(_uri(_withQuery('/api/workforce/snapshot', {
      if ((cwd?.trim() ?? '').isNotEmpty) 'workspaceRoot': cwd!.trim(),
      if ((teamId?.trim() ?? '').isNotEmpty) 'team_id': teamId!.trim(),
      if ((agentId?.trim() ?? '').isNotEmpty) 'agent_id': agentId!.trim(),
      if (limit > 0) 'limit': '$limit',
    })));
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    final body = _jsonMap(jsonDecode(response.body));
    final snapshot = _jsonMap(body['snapshot']);
    if (snapshot.isEmpty) {
      return RuntimeWorkforce.fromJson(body);
    }
    final source = _string(body['source']).trim();
    final agents = _list(snapshot['agents']).map(_jsonMap).toList();
    final usedAgentIds = <String>{};
    final teams = _list(snapshot['teams']).map((item) {
      final team = Map<String, dynamic>.from(_jsonMap(item));
      final teamId = _string(team['team_id'] ?? team['teamId'] ?? team['id']);
      final teamAgentIds =
          _stringList(team['agent_ids'] ?? team['agentIds']).toSet();
      final teamAgents = agents.where((agent) {
        final agentId =
            _string(agent['agent_id'] ?? agent['agentId'] ?? agent['id']);
        final agentTeamId = _string(agent['team_id'] ?? agent['teamId']);
        final belongs = (teamId.isNotEmpty && agentTeamId == teamId) ||
            (agentId.isNotEmpty && teamAgentIds.contains(agentId));
        if (belongs && agentId.isNotEmpty) {
          usedAgentIds.add(agentId);
        }
        return belongs;
      }).toList();
      if (teamAgents.isNotEmpty) {
        team['agents'] = teamAgents;
        team['agent_count'] = teamAgents.length;
      }
      return team;
    }).toList();
    final standaloneAgents = agents.where((agent) {
      final agentId =
          _string(agent['agent_id'] ?? agent['agentId'] ?? agent['id']);
      return agentId.isEmpty || !usedAgentIds.contains(agentId);
    }).toList();
    return RuntimeWorkforce.fromJson({
      ...snapshot,
      'teams': teams,
      'agents': standaloneAgents,
      if (source.isNotEmpty) 'source': source,
    });
  }

  Future<void> stopTurn({
    String? chatId,
    String? workspaceRoot,
  }) async {
    final body = <String, String>{};
    final trimmedChatId = chatId?.trim() ?? '';
    if (trimmedChatId.isNotEmpty) {
      body['chatId'] = trimmedChatId;
    }
    final trimmedWorkspace = workspaceRoot?.trim() ?? '';
    if (trimmedWorkspace.isNotEmpty) {
      body['workspaceRoot'] = trimmedWorkspace;
    }
    final response = await _client.post(
      _uri('/api/turn/stop'),
      headers: {'Content-Type': 'application/json'},
      body: jsonEncode(body),
    );
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
  }

  Future<RuntimeSettings> fetchSettings() async {
    final response = await _client.get(_uri('/api/settings'));
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return RuntimeSettings.fromJson(_jsonMap(jsonDecode(response.body)));
  }

  Future<SessionPersistenceStatus> fetchSessionPersistence({
    String? cwd,
  }) async {
    final response = await _client
        .get(_uri(_withWorkspaceQuery('/api/session-persistence', cwd)));
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return SessionPersistenceStatus.fromJson(
      _jsonMap(jsonDecode(response.body)),
    );
  }

  Future<SessionPersistenceActionResult> runSessionPersistenceAction(
    String action, {
    String? cwd,
    String? sqlitePath,
  }) async {
    final body = <String, String>{
      'action': action,
    };
    final trimmedSQLitePath = sqlitePath?.trim() ?? '';
    if (trimmedSQLitePath.isNotEmpty) {
      body['sqlitePath'] = trimmedSQLitePath;
    }
    final response = await _client.post(
      _uri(_withWorkspaceQuery('/api/session-persistence', cwd)),
      headers: {'Content-Type': 'application/json'},
      body: jsonEncode(body),
    );
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return SessionPersistenceActionResult.fromJson(
      _jsonMap(jsonDecode(response.body)),
    );
  }

  Future<TailnetRuntimeStatus> fetchTailnetStatus() async {
    final response = await _client.get(_uri('/api/tailscale/status'));
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return TailnetRuntimeStatus.fromJson(_jsonMap(jsonDecode(response.body)));
  }

  Future<List<TailnetDevice>> fetchTailnetDevices() async {
    final response = await _client.get(_uri('/api/tailscale/devices'));
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    final body = _jsonMap(jsonDecode(response.body));
    return _list(body['devices'])
        .map((item) => TailnetDevice.fromJson(_jsonMap(item)))
        .toList();
  }

  Future<List<TailnetUser>> fetchTailnetUsers() async {
    final response = await _client.get(_uri('/api/tailscale/users'));
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    final body = _jsonMap(jsonDecode(response.body));
    return _list(body['users'])
        .map((item) => TailnetUser.fromJson(_jsonMap(item)))
        .toList();
  }

  Future<List<TailnetKey>> fetchTailnetKeys({bool all = false}) async {
    final response = await _client.get(_uri(
      all ? '/api/tailscale/keys?all=true' : '/api/tailscale/keys',
    ));
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    final body = _jsonMap(jsonDecode(response.body));
    return _list(body['keys'])
        .map((item) => TailnetKey.fromJson(_jsonMap(item)))
        .toList();
  }

  Future<TailnetPolicyPreview> fetchTailnetPolicyPreview() async {
    final response = await _client.get(_uri('/api/tailscale/policy/preview'));
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return TailnetPolicyPreview.fromJson(_jsonMap(jsonDecode(response.body)));
  }

  Future<RuntimeSettings> updateSettings(RuntimeSettings settings) async {
    final response = await _client.post(
      _uri('/api/settings'),
      headers: {'Content-Type': 'application/json'},
      body: jsonEncode(settings.toJson()),
    );
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return RuntimeSettings.fromJson(_jsonMap(jsonDecode(response.body)));
  }

  Future<RuntimeSettings> updateWorkspaceSettings(
      WorkspaceSettingsPatch patch) async {
    final response = await _client.post(
      _uri('/api/settings'),
      headers: {'Content-Type': 'application/json'},
      body: jsonEncode(patch.toJson()),
    );
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return RuntimeSettings.fromJson(_jsonMap(jsonDecode(response.body)));
  }

  Future<RuntimeSettingsValidationResult> validateRawSettings(
    String rawJson, {
    String scope = 'project',
  }) async {
    final response = await _client.post(
      _uri('/api/settings/validate'),
      headers: {'Content-Type': 'application/json'},
      body: jsonEncode({'rawJson': rawJson, 'settingsScope': scope}),
    );
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return RuntimeSettingsValidationResult.fromJson(
      _jsonMap(jsonDecode(response.body)),
    );
  }

  Future<RuntimeSettings> updateRawSettings(
    String rawJson, {
    String scope = 'project',
  }) async {
    final response = await _client.post(
      _uri('/api/settings'),
      headers: {'Content-Type': 'application/json'},
      body: jsonEncode({'rawJson': rawJson, 'settingsScope': scope}),
    );
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return RuntimeSettings.fromJson(_jsonMap(jsonDecode(response.body)));
  }

  Future<RuntimeSettings> updatePermissionMode(String permissionMode) async {
    final response = await _client.post(
      _uri('/api/settings'),
      headers: {'Content-Type': 'application/json'},
      body: jsonEncode({
        'permissionMode': normalizePermissionMode(permissionMode),
      }),
    );
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    final body = _jsonMap(jsonDecode(response.body));
    if (!body.containsKey('permissionMode')) {
      throw TasteCodeApiException(
        426,
        'Runtime server accepted settings but does not support permissionMode updates. Restart the TasteCode runtime API with the latest build.',
      );
    }
    return RuntimeSettings.fromJson(body);
  }

  Future<void> answerAsk(String id, String answer) async {
    final response = await _client.post(
      _uri('/api/ask/$id'),
      headers: {'Content-Type': 'application/json'},
      body: jsonEncode({'answer': answer}),
    );
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
  }

  Future<ProjectSuperpowerState> fetchProjectSuperpower(
      String projectId) async {
    final response = await _client.get(_uri(
      '/api/gateway/projects/${Uri.encodeComponent(projectId)}/superpower',
    ));
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return ProjectSuperpowerState.fromJson(jsonDecode(response.body));
  }

  Future<ProjectSuperpowerState> startProjectSuperpower(
    String projectId, {
    String skill = 'brainstorming',
    String args = '',
    String mode = '',
  }) async {
    final body = <String, String>{'skill': skill, 'args': args};
    if (mode.trim().isNotEmpty) {
      body['mode'] = mode.trim();
    }
    final response = await _client.post(
      _uri(
        '/api/gateway/projects/${Uri.encodeComponent(projectId)}/superpower/start',
      ),
      headers: {'Content-Type': 'application/json'},
      body: jsonEncode(body),
    );
    if (response.statusCode != 201) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return ProjectSuperpowerState.fromJson(jsonDecode(response.body));
  }

  Future<ProjectSuperpowerState> requestProjectSuperpowerMilestone(
    String projectId,
    String milestone, {
    String note = '',
    String specPath = '',
    String specCommit = '',
  }) async {
    final response = await _client.post(
      _uri(
        '/api/gateway/projects/${Uri.encodeComponent(projectId)}/superpower/milestones',
      ),
      headers: {'Content-Type': 'application/json'},
      body: jsonEncode({
        'milestone': milestone,
        'note': note,
        'spec_path': specPath,
        'spec_commit': specCommit,
      }),
    );
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return ProjectSuperpowerState.fromJson(jsonDecode(response.body));
  }

  Future<ProjectSuperpowerState> approveProjectSuperpower(
    String projectId, {
    String note = 'approved',
  }) async {
    final response = await _client.post(
      _uri(
        '/api/gateway/projects/${Uri.encodeComponent(projectId)}/superpower/approve',
      ),
      headers: {'Content-Type': 'application/json'},
      body: jsonEncode({'note': note}),
    );
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return ProjectSuperpowerState.fromJson(jsonDecode(response.body));
  }

  Uri _uri(String path) => Uri.parse('$baseUrl$path');

  String _withWorkspaceQuery(String path, String? cwd) {
    final workspace = cwd?.trim() ?? '';
    if (workspace.isEmpty) {
      return path;
    }
    return _withQuery(path, {'workspaceRoot': workspace});
  }

  String _withQuery(String path, Map<String, String> params) {
    final filtered = <String, String>{
      for (final entry in params.entries)
        if (entry.value.trim().isNotEmpty) entry.key: entry.value.trim(),
    };
    if (filtered.isEmpty) {
      return path;
    }
    final separator = path.contains('?') ? '&' : '?';
    final query = filtered.entries
        .map((entry) =>
            '${Uri.encodeQueryComponent(entry.key)}=${Uri.encodeQueryComponent(entry.value)}')
        .join('&');
    return '$path$separator$query';
  }

  void dispose() {
    _client.close();
  }
}

const _shortRequestTimeout = Duration(seconds: 5);

bool isTasteCodeConnectionError(Object error) {
  final text = error.toString().toLowerCase();
  return error is TimeoutException ||
      error is io.SocketException ||
      error is http.ClientException ||
      text.contains('connection refused') ||
      text.contains('connection reset') ||
      text.contains('connection closed') ||
      text.contains('failed host lookup') ||
      text.contains('network is unreachable') ||
      text.contains('timed out');
}

class _TasteCodeAuthClient extends http.BaseClient {
  _TasteCodeAuthClient(
    this._inner, {
    String pairingToken = '',
    String runtimeAuthToken = '',
  })  : _pairingToken = pairingToken.trim(),
        _runtimeAuthToken = runtimeAuthToken.trim();

  final http.Client _inner;
  final String _pairingToken;
  final String _runtimeAuthToken;

  @override
  Future<http.StreamedResponse> send(http.BaseRequest request) {
    final token =
        _runtimeAuthToken.isNotEmpty ? _runtimeAuthToken : _pairingToken;
    if (token.isNotEmpty && !request.headers.containsKey('Authorization')) {
      request.headers['Authorization'] = 'Bearer $token';
    }
    return _inner.send(request);
  }

  @override
  void close() {
    _inner.close();
    super.close();
  }
}

class TasteCodeApiErrorDetail {
  const TasteCodeApiErrorDetail({
    this.code = '',
    this.message = '',
    this.detail = '',
    this.retryable = false,
    this.field = '',
    this.stage = '',
    this.suggestion = '',
  });

  factory TasteCodeApiErrorDetail.fromJson(Map<String, dynamic> json) {
    return TasteCodeApiErrorDetail(
      code: _string(json['code']),
      message: _string(json['message']),
      detail: _string(json['detail']),
      retryable: _bool(json['retryable']),
      field: _string(json['field']),
      stage: _string(json['stage']),
      suggestion: _string(json['suggestion']),
    );
  }

  final String code;
  final String message;
  final String detail;
  final bool retryable;
  final String field;
  final String stage;
  final String suggestion;
}

class TasteCodeApiException implements Exception {
  TasteCodeApiException(this.statusCode, this.body)
      : apiError = _parseApiError(body);

  final int statusCode;
  final String body;
  final TasteCodeApiErrorDetail? apiError;

  String get suggestion => apiError?.suggestion ?? '';
  bool get retryable => apiError?.retryable ?? false;

  String get userMessage {
    final structuredMessage = apiError?.message.trim() ?? '';
    if (structuredMessage.isNotEmpty) {
      return structuredMessage;
    }
    final legacy = _legacyErrorMessage(body).trim();
    final lower = legacy.toLowerCase();
    if (lower.contains('pairing code expired')) {
      return 'Pairing code expired. Refresh Server Control on your Mac and enter the current code.';
    }
    if (lower.contains('invalid pairing code')) {
      return 'Invalid pairing code. Check the code shown on your Mac and try again.';
    }
    if (lower.contains('runtime pairing token required') || statusCode == 401) {
      return 'This runtime rejected the saved pairing token. Forget this runtime and pair again.';
    }
    if (lower.contains('failed host lookup') ||
        lower.contains('connection refused')) {
      return 'Runtime unreachable. Check that your Mac is awake, the runtime is running, and the public tunnel is active.';
    }
    return legacy.isEmpty
        ? 'TasteCode request failed with status $statusCode.'
        : legacy;
  }

  static TasteCodeApiErrorDetail? _parseApiError(String rawBody) {
    try {
      final decoded = jsonDecode(rawBody);
      final map = _jsonMap(decoded);
      final error = map['error'];
      if (error is Map) {
        final detail = TasteCodeApiErrorDetail.fromJson(_jsonMap(error));
        if (detail.code.trim().isNotEmpty ||
            detail.message.trim().isNotEmpty ||
            detail.detail.trim().isNotEmpty) {
          return detail;
        }
      }
      final message = _string(map['message']).trim();
      if (message.isNotEmpty) {
        return TasteCodeApiErrorDetail(message: message);
      }
    } catch (_) {
      // Legacy non-JSON error body.
    }
    return null;
  }

  static String _legacyErrorMessage(String rawBody) {
    try {
      final decoded = jsonDecode(rawBody);
      if (decoded is Map) {
        final map = _jsonMap(decoded);
        final error = map['error'];
        if (error is String && error.trim().isNotEmpty) {
          return error.trim();
        }
        final message = _string(map['message']).trim();
        if (message.isNotEmpty) {
          return message;
        }
      }
    } catch (_) {
      // Not JSON; use raw body below.
    }
    return rawBody.trim();
  }

  @override
  String toString() => 'HTTP $statusCode: $userMessage';
}

class WorkspaceSettingsEnvelope {
  WorkspaceSettingsEnvelope({
    required this.settings,
    required this.secrets,
    required this.schemaVersion,
  });

  factory WorkspaceSettingsEnvelope.defaults() => WorkspaceSettingsEnvelope(
        settings: WorkspaceSettingsBody.defaults(),
        secrets: const {},
        schemaVersion: 1,
      );

  factory WorkspaceSettingsEnvelope.fromJson(Map<String, dynamic> json) {
    return WorkspaceSettingsEnvelope(
      settings: WorkspaceSettingsBody.fromJson(_jsonMap(json['settings'])),
      secrets: {
        for (final entry in _jsonMap(json['secrets']).entries)
          entry.key: SettingsSecretState.fromJson(_jsonMap(entry.value)),
      },
      schemaVersion: _int(json['schemaVersion'], fallback: 1),
    );
  }

  final WorkspaceSettingsBody settings;
  final Map<String, SettingsSecretState> secrets;
  final int schemaVersion;
}

class WorkspaceSettingsPatch {
  WorkspaceSettingsPatch({required this.settings});

  final WorkspaceSettingsBody settings;

  Map<String, dynamic> toJson() => {'settings': settings.toJson()};
}

class WorkspaceSettingsBody {
  WorkspaceSettingsBody({
    required this.teamAgent,
    required this.monitor,
    TailscaleSettingsView? tailscale,
    required this.agentModelRouting,
    required this.providers,
    required this.models,
    required this.performance,
  }) : tailscale = tailscale ?? TailscaleSettingsView.defaults();

  factory WorkspaceSettingsBody.defaults() => WorkspaceSettingsBody(
        teamAgent: TeamAgentSettings.defaults(),
        monitor: MonitorSettingsView.defaults(),
        tailscale: TailscaleSettingsView.defaults(),
        agentModelRouting: const {'enabled': false},
        providers: const {},
        models: const {},
        performance: const {},
      );

  factory WorkspaceSettingsBody.fromJson(Map<String, dynamic> json) {
    return WorkspaceSettingsBody(
      teamAgent: TeamAgentSettings.fromJson(_jsonMap(json['teamAgent'])),
      monitor: MonitorSettingsView.fromJson(_jsonMap(json['monitor'])),
      tailscale: TailscaleSettingsView.fromJson(_jsonMap(json['tailscale'])),
      agentModelRouting:
          Map<String, dynamic>.from(_jsonMap(json['agentModelRouting'])),
      providers: Map<String, dynamic>.from(_jsonMap(json['providers'])),
      models: Map<String, dynamic>.from(_jsonMap(json['models'])),
      performance: Map<String, dynamic>.from(_jsonMap(json['performance'])),
    );
  }

  final TeamAgentSettings teamAgent;
  final MonitorSettingsView monitor;
  final TailscaleSettingsView tailscale;
  final Map<String, dynamic> agentModelRouting;
  final Map<String, dynamic> providers;
  final Map<String, dynamic> models;
  final Map<String, dynamic> performance;

  Map<String, dynamic> toJson() => {
        'teamAgent': teamAgent.toJson(),
        'monitor': monitor.toJson(),
        'tailscale': tailscale.toJson(),
        'agentModelRouting': agentModelRouting,
        'providers': providers,
        'models': models,
        'performance': performance,
      };
}

class TeamAgentSettings {
  TeamAgentSettings({
    required this.laneCount,
    required this.isolateWorkspace,
    required this.privacy,
    required this.timeoutSeconds,
    required this.defaultProvider,
    required this.defaultModel,
    required this.defaultBaseURL,
    required this.defaultResponsibility,
    required this.defaultComplexity,
  });

  factory TeamAgentSettings.defaults() => TeamAgentSettings(
        laneCount: 3,
        isolateWorkspace: true,
        privacy: 'allow_cloud',
        timeoutSeconds: 600,
        defaultProvider: '',
        defaultModel: '',
        defaultBaseURL: '',
        defaultResponsibility: '',
        defaultComplexity: '',
      );

  factory TeamAgentSettings.fromJson(Map<String, dynamic> json) {
    final defaults = TeamAgentSettings.defaults();
    return TeamAgentSettings(
      laneCount: _int(json['laneCount'], fallback: defaults.laneCount),
      isolateWorkspace:
          _bool(json['isolateWorkspace'], fallback: defaults.isolateWorkspace),
      privacy: _string(json['privacy'], fallback: defaults.privacy),
      timeoutSeconds:
          _int(json['timeoutSeconds'], fallback: defaults.timeoutSeconds),
      defaultProvider: _string(json['defaultProvider']),
      defaultModel: _string(json['defaultModel']),
      defaultBaseURL: _string(json['defaultBaseURL']),
      defaultResponsibility: _string(json['defaultResponsibility']),
      defaultComplexity: _string(json['defaultComplexity']),
    );
  }

  final int laneCount;
  final bool isolateWorkspace;
  final String privacy;
  final int timeoutSeconds;
  final String defaultProvider;
  final String defaultModel;
  final String defaultBaseURL;
  final String defaultResponsibility;
  final String defaultComplexity;

  TeamAgentSettings copyWith({
    int? laneCount,
    bool? isolateWorkspace,
    String? privacy,
    int? timeoutSeconds,
    String? defaultProvider,
    String? defaultModel,
    String? defaultBaseURL,
    String? defaultResponsibility,
    String? defaultComplexity,
  }) {
    return TeamAgentSettings(
      laneCount: laneCount ?? this.laneCount,
      isolateWorkspace: isolateWorkspace ?? this.isolateWorkspace,
      privacy: privacy ?? this.privacy,
      timeoutSeconds: timeoutSeconds ?? this.timeoutSeconds,
      defaultProvider: defaultProvider ?? this.defaultProvider,
      defaultModel: defaultModel ?? this.defaultModel,
      defaultBaseURL: defaultBaseURL ?? this.defaultBaseURL,
      defaultResponsibility:
          defaultResponsibility ?? this.defaultResponsibility,
      defaultComplexity: defaultComplexity ?? this.defaultComplexity,
    );
  }

  Map<String, dynamic> toJson() => {
        'laneCount': laneCount,
        'isolateWorkspace': isolateWorkspace,
        'privacy': privacy,
        'timeoutSeconds': timeoutSeconds,
        'defaultProvider': defaultProvider,
        'defaultModel': defaultModel,
        'defaultBaseURL': defaultBaseURL,
        'defaultResponsibility': defaultResponsibility,
        'defaultComplexity': defaultComplexity,
      };
}

class MonitorSettingsView {
  MonitorSettingsView({
    required this.enabled,
    required this.coordinatorURL,
    required this.runtimeID,
    required this.name,
    required this.labels,
    required this.snapshotIntervalMs,
    required this.queueSize,
  });

  factory MonitorSettingsView.defaults() => MonitorSettingsView(
        enabled: false,
        coordinatorURL: '',
        runtimeID: '',
        name: '',
        labels: const {},
        snapshotIntervalMs: 5000,
        queueSize: 128,
      );

  factory MonitorSettingsView.fromJson(Map<String, dynamic> json) {
    final defaults = MonitorSettingsView.defaults();
    return MonitorSettingsView(
      enabled: _bool(json['enabled'], fallback: defaults.enabled),
      coordinatorURL: _string(json['coordinatorURL']),
      runtimeID: _string(json['runtimeID']),
      name: _string(json['name']),
      labels: {
        for (final entry in _jsonMap(json['labels']).entries)
          entry.key: _string(entry.value),
      },
      snapshotIntervalMs: _int(json['snapshotIntervalMs'],
          fallback: defaults.snapshotIntervalMs),
      queueSize: _int(json['queueSize'], fallback: defaults.queueSize),
    );
  }

  final bool enabled;
  final String coordinatorURL;
  final String runtimeID;
  final String name;
  final Map<String, String> labels;
  final int snapshotIntervalMs;
  final int queueSize;

  MonitorSettingsView copyWith({
    bool? enabled,
    String? coordinatorURL,
    String? runtimeID,
    String? name,
    Map<String, String>? labels,
    int? snapshotIntervalMs,
    int? queueSize,
  }) {
    return MonitorSettingsView(
      enabled: enabled ?? this.enabled,
      coordinatorURL: coordinatorURL ?? this.coordinatorURL,
      runtimeID: runtimeID ?? this.runtimeID,
      name: name ?? this.name,
      labels: labels ?? this.labels,
      snapshotIntervalMs: snapshotIntervalMs ?? this.snapshotIntervalMs,
      queueSize: queueSize ?? this.queueSize,
    );
  }

  Map<String, dynamic> toJson() => {
        'enabled': enabled,
        'coordinatorURL': coordinatorURL,
        'runtimeID': runtimeID,
        'name': name,
        'labels': labels,
        'snapshotIntervalMs': snapshotIntervalMs,
        'queueSize': queueSize,
      };
}

class TailscaleSettingsView {
  TailscaleSettingsView({
    required this.enabled,
    required this.hostname,
    required this.stateDir,
    required this.clientID,
    required this.ephemeral,
    required this.tags,
    required this.serveRuntimeAPI,
    required this.serveMonitor,
    required this.listenPort,
    required this.allowFunnel,
    required this.adminAPI,
  });

  factory TailscaleSettingsView.defaults() => TailscaleSettingsView(
        enabled: false,
        hostname: '',
        stateDir: '',
        clientID: '',
        ephemeral: true,
        tags: const ['tag:tastecode-runtime'],
        serveRuntimeAPI: true,
        serveMonitor: false,
        listenPort: 8765,
        allowFunnel: false,
        adminAPI: TailscaleAdminSettingsView.defaults(),
      );

  factory TailscaleSettingsView.fromJson(Map<String, dynamic> json) {
    final defaults = TailscaleSettingsView.defaults();
    final tags = _stringList(json['tags'])
        .where((tag) => tag.trim().isNotEmpty)
        .toList();
    return TailscaleSettingsView(
      enabled: _bool(json['enabled'], fallback: defaults.enabled),
      hostname: _string(json['hostname']),
      stateDir: _string(json['stateDir']),
      clientID: _string(json['clientID']),
      ephemeral: _bool(json['ephemeral'], fallback: defaults.ephemeral),
      tags: tags.isEmpty ? defaults.tags : tags,
      serveRuntimeAPI:
          _bool(json['serveRuntimeAPI'], fallback: defaults.serveRuntimeAPI),
      serveMonitor:
          _bool(json['serveMonitor'], fallback: defaults.serveMonitor),
      listenPort: _int(json['listenPort'], fallback: defaults.listenPort),
      allowFunnel: _bool(json['allowFunnel']),
      adminAPI: TailscaleAdminSettingsView.fromJson(_jsonMap(json['adminAPI'])),
    );
  }

  final bool enabled;
  final String hostname;
  final String stateDir;
  final String clientID;
  final bool ephemeral;
  final List<String> tags;
  final bool serveRuntimeAPI;
  final bool serveMonitor;
  final int listenPort;
  final bool allowFunnel;
  final TailscaleAdminSettingsView adminAPI;

  TailscaleSettingsView copyWith({
    bool? enabled,
    String? hostname,
    String? stateDir,
    String? clientID,
    bool? ephemeral,
    List<String>? tags,
    bool? serveRuntimeAPI,
    bool? serveMonitor,
    int? listenPort,
    bool? allowFunnel,
    TailscaleAdminSettingsView? adminAPI,
  }) {
    return TailscaleSettingsView(
      enabled: enabled ?? this.enabled,
      hostname: hostname ?? this.hostname,
      stateDir: stateDir ?? this.stateDir,
      clientID: clientID ?? this.clientID,
      ephemeral: ephemeral ?? this.ephemeral,
      tags: tags ?? this.tags,
      serveRuntimeAPI: serveRuntimeAPI ?? this.serveRuntimeAPI,
      serveMonitor: serveMonitor ?? this.serveMonitor,
      listenPort: listenPort ?? this.listenPort,
      allowFunnel: allowFunnel ?? this.allowFunnel,
      adminAPI: adminAPI ?? this.adminAPI,
    );
  }

  Map<String, dynamic> toJson() => {
        'enabled': enabled,
        'hostname': hostname,
        'stateDir': stateDir,
        'clientID': clientID,
        'ephemeral': ephemeral,
        'tags': tags,
        'serveRuntimeAPI': serveRuntimeAPI,
        'serveMonitor': serveMonitor,
        'listenPort': listenPort,
        'allowFunnel': allowFunnel,
        'adminAPI': adminAPI.toJson(),
      };
}

class TailscaleAdminSettingsView {
  TailscaleAdminSettingsView({
    required this.enabled,
    required this.tailnet,
    required this.oauthClientID,
    required this.scopes,
  });

  factory TailscaleAdminSettingsView.defaults() => TailscaleAdminSettingsView(
        enabled: false,
        tailnet: '',
        oauthClientID: '',
        scopes: const ['all:read'],
      );

  factory TailscaleAdminSettingsView.fromJson(Map<String, dynamic> json) {
    final defaults = TailscaleAdminSettingsView.defaults();
    final scopes = _stringList(json['scopes'])
        .where((scope) => scope.trim().isNotEmpty)
        .toList();
    return TailscaleAdminSettingsView(
      enabled: _bool(json['enabled'], fallback: defaults.enabled),
      tailnet: _string(json['tailnet']),
      oauthClientID: _string(json['oauthClientID']),
      scopes: scopes.isEmpty ? defaults.scopes : scopes,
    );
  }

  final bool enabled;
  final String tailnet;
  final String oauthClientID;
  final List<String> scopes;

  TailscaleAdminSettingsView copyWith({
    bool? enabled,
    String? tailnet,
    String? oauthClientID,
    List<String>? scopes,
  }) {
    return TailscaleAdminSettingsView(
      enabled: enabled ?? this.enabled,
      tailnet: tailnet ?? this.tailnet,
      oauthClientID: oauthClientID ?? this.oauthClientID,
      scopes: scopes ?? this.scopes,
    );
  }

  Map<String, dynamic> toJson() => {
        'enabled': enabled,
        'tailnet': tailnet,
        'oauthClientID': oauthClientID,
        'scopes': scopes,
      };
}

class SettingsSecretState {
  SettingsSecretState({required this.configured, required this.source});

  factory SettingsSecretState.fromJson(Map<String, dynamic> json) {
    return SettingsSecretState(
      configured: _bool(json['configured']),
      source: _string(json['source']),
    );
  }

  final bool configured;
  final String source;
}

class RuntimeSettingsValidationError {
  const RuntimeSettingsValidationError({
    required this.field,
    required this.message,
  });

  factory RuntimeSettingsValidationError.fromJson(Map<String, dynamic> json) {
    return RuntimeSettingsValidationError(
      field: _string(json['field']),
      message: _string(json['message']),
    );
  }

  final String field;
  final String message;

  String get displayText {
    final trimmedField = field.trim();
    final trimmedMessage = message.trim();
    if (trimmedField.isEmpty) {
      return trimmedMessage;
    }
    if (trimmedMessage.isEmpty) {
      return trimmedField;
    }
    return '$trimmedField: $trimmedMessage';
  }
}

class RuntimeSettingsValidationResult {
  const RuntimeSettingsValidationResult({
    required this.ok,
    required this.errors,
  });

  factory RuntimeSettingsValidationResult.fromJson(Map<String, dynamic> json) {
    return RuntimeSettingsValidationResult(
      ok: _bool(json['ok']),
      errors: _list(json['errors'])
          .map(
              (item) => RuntimeSettingsValidationError.fromJson(_jsonMap(item)))
          .toList(),
    );
  }

  final bool ok;
  final List<RuntimeSettingsValidationError> errors;

  String get summary {
    if (errors.isEmpty) {
      return ok ? 'Settings JSON is valid.' : 'Settings JSON is invalid.';
    }
    return errors.map((error) => error.displayText).join('\n');
  }
}

class RuntimeSettings {
  RuntimeSettings({
    required this.permissionMode,
    WorkspaceSettingsEnvelope? workspace,
    this.restartRequired = false,
    this.parseError = '',
    this.settingsPath = '',
    this.rawJson = '',
    this.projectSettingsPath = '',
    this.projectRawJson = '',
    this.userSettingsPath = '',
    this.userRawJson = '',
  }) : workspace = workspace ?? WorkspaceSettingsEnvelope.defaults();

  factory RuntimeSettings.fromJson(Map<String, dynamic> json) {
    final settingsPath = _string(json['settingsPath']);
    final rawJson = _string(json['rawJson']);
    return RuntimeSettings(
      permissionMode: normalizePermissionMode(
        _string(
          json['permissionMode'],
          fallback: tcPermissionModeDangerFullAccess,
        ),
      ),
      settingsPath: settingsPath,
      rawJson: rawJson,
      projectSettingsPath:
          _string(json['projectSettingsPath'], fallback: settingsPath),
      projectRawJson: _string(json['projectRawJson'], fallback: rawJson),
      userSettingsPath: _string(json['userSettingsPath']),
      userRawJson: _string(json['userRawJson']),
      workspace: WorkspaceSettingsEnvelope.fromJson(json),
      restartRequired: _bool(json['restartRequired']),
      parseError: _string(json['parseError']),
    );
  }

  final String permissionMode;
  final WorkspaceSettingsEnvelope workspace;
  final bool restartRequired;
  final String parseError;
  final String settingsPath;
  final String rawJson;
  final String projectSettingsPath;
  final String projectRawJson;
  final String userSettingsPath;
  final String userRawJson;

  Map<String, dynamic> toJson() => {
        'permissionMode': normalizePermissionMode(permissionMode),
      };
}

const sessionPersistenceActionMigrateJSONLToSQLite = 'migrate-jsonl-to-sqlite';
const sessionPersistenceActionRestoreSQLiteToJSONL = 'restore-sqlite-to-jsonl';

class SessionPersistenceStatus {
  const SessionPersistenceStatus({
    required this.backend,
    required this.workspaceRoot,
    required this.sqlitePath,
    required this.postgresDsnEnv,
    required this.postgresConfigured,
    required this.activeSessions,
    required this.jsonlSessions,
    required this.sqliteSessions,
    required this.activeError,
    required this.jsonlError,
    required this.sqliteError,
  });

  factory SessionPersistenceStatus.fromJson(Map<String, dynamic> json) {
    return SessionPersistenceStatus(
      backend: _string(json['backend'], fallback: 'jsonl'),
      workspaceRoot: _string(json['workspaceRoot']),
      sqlitePath: _string(json['sqlitePath']),
      postgresDsnEnv: _string(json['postgresDsnEnv']),
      postgresConfigured: _bool(json['postgresConfigured']),
      activeSessions: _int(json['activeSessions']),
      jsonlSessions: _int(json['jsonlSessions']),
      sqliteSessions: _int(json['sqliteSessions']),
      activeError: _string(json['activeError']),
      jsonlError: _string(json['jsonlError']),
      sqliteError: _string(json['sqliteError']),
    );
  }

  final String backend;
  final String workspaceRoot;
  final String sqlitePath;
  final String postgresDsnEnv;
  final bool postgresConfigured;
  final int activeSessions;
  final int jsonlSessions;
  final int sqliteSessions;
  final String activeError;
  final String jsonlError;
  final String sqliteError;

  bool get hasError =>
      activeError.trim().isNotEmpty ||
      jsonlError.trim().isNotEmpty ||
      sqliteError.trim().isNotEmpty;
}

class SessionPersistenceActionResult {
  const SessionPersistenceActionResult({
    required this.kind,
    required this.action,
    required this.workspaceRoot,
    required this.from,
    required this.to,
    required this.sqlitePath,
    required this.imported,
    required this.skipped,
    required this.sources,
    required this.status,
  });

  factory SessionPersistenceActionResult.fromJson(Map<String, dynamic> json) {
    return SessionPersistenceActionResult(
      kind: _string(json['kind']),
      action: _string(json['action']),
      workspaceRoot: _string(json['workspaceRoot']),
      from: _string(json['from']),
      to: _string(json['to']),
      sqlitePath: _string(json['sqlitePath']),
      imported: _int(json['imported']),
      skipped: _int(json['skipped']),
      sources: _int(json['sources']),
      status: SessionPersistenceStatus.fromJson(_jsonMap(json['status'])),
    );
  }

  final String kind;
  final String action;
  final String workspaceRoot;
  final String from;
  final String to;
  final String sqlitePath;
  final int imported;
  final int skipped;
  final int sources;
  final SessionPersistenceStatus status;
}

class TailnetRuntimeStatus {
  TailnetRuntimeStatus({
    required this.enabled,
    required this.state,
    required this.hostname,
    required this.tailscaleIPv4,
    required this.tailscaleIPv6,
    required this.remoteUrl,
    required this.funnelUrl,
    required this.authUrl,
    required this.authMode,
    required this.tags,
    required this.serveRuntimeAPI,
    required this.serveMonitor,
    required this.allowFunnel,
    required this.lastError,
  });

  factory TailnetRuntimeStatus.fromJson(Map<String, dynamic> json) {
    return TailnetRuntimeStatus(
      enabled: _bool(json['enabled']),
      state: _string(json['state'], fallback: 'disabled'),
      hostname: _string(json['hostname']),
      tailscaleIPv4: _string(json['tailscaleIPv4']),
      tailscaleIPv6: _string(json['tailscaleIPv6']),
      remoteUrl: _string(json['remoteUrl']),
      funnelUrl: _string(json['funnelUrl']),
      authUrl: _string(json['authUrl']),
      authMode: _string(json['authMode']),
      tags: _stringList(json['tags']),
      serveRuntimeAPI: _bool(json['serveRuntimeAPI']),
      serveMonitor: _bool(json['serveMonitor']),
      allowFunnel: _bool(json['allowFunnel']),
      lastError: _string(json['lastError']),
    );
  }

  final bool enabled;
  final String state;
  final String hostname;
  final String tailscaleIPv4;
  final String tailscaleIPv6;
  final String remoteUrl;
  final String funnelUrl;
  final String authUrl;
  final String authMode;
  final List<String> tags;
  final bool serveRuntimeAPI;
  final bool serveMonitor;
  final bool allowFunnel;
  final String lastError;
}

class TailnetDevice {
  TailnetDevice({
    required this.id,
    required this.nodeId,
    required this.name,
    required this.hostname,
    required this.user,
    required this.addresses,
    required this.os,
    required this.clientVersion,
    required this.tags,
    required this.authorized,
    required this.keyExpiryDisabled,
    required this.expires,
    required this.lastSeen,
    required this.connectedToControl,
    required this.isEphemeral,
    required this.isExternal,
    required this.blocksIncomingConnections,
    required this.updateAvailable,
    required this.advertisedRoutes,
    required this.enabledRoutes,
  });

  factory TailnetDevice.fromJson(Map<String, dynamic> json) => TailnetDevice(
        id: _string(json['id']),
        nodeId: _string(json['nodeId']),
        name: _string(json['name']),
        hostname: _string(json['hostname']),
        user: _string(json['user']),
        addresses: _stringList(json['addresses']),
        os: _string(json['os']),
        clientVersion: _string(json['clientVersion']),
        tags: _stringList(json['tags']),
        authorized: _bool(json['authorized']),
        keyExpiryDisabled: _bool(json['keyExpiryDisabled']),
        expires: _string(json['expires']),
        lastSeen: _string(json['lastSeen']),
        connectedToControl: _bool(json['connectedToControl']),
        isEphemeral: _bool(json['isEphemeral']),
        isExternal: _bool(json['isExternal']),
        blocksIncomingConnections: _bool(json['blocksIncomingConnections']),
        updateAvailable: _bool(json['updateAvailable']),
        advertisedRoutes: _stringList(json['advertisedRoutes']),
        enabledRoutes: _stringList(json['enabledRoutes']),
      );

  final String id;
  final String nodeId;
  final String name;
  final String hostname;
  final String user;
  final List<String> addresses;
  final String os;
  final String clientVersion;
  final List<String> tags;
  final bool authorized;
  final bool keyExpiryDisabled;
  final String expires;
  final String lastSeen;
  final bool connectedToControl;
  final bool isEphemeral;
  final bool isExternal;
  final bool blocksIncomingConnections;
  final bool updateAvailable;
  final List<String> advertisedRoutes;
  final List<String> enabledRoutes;
}

class TailnetUser {
  TailnetUser({
    required this.id,
    required this.displayName,
    required this.loginName,
    required this.tailnetId,
    required this.created,
    required this.type,
    required this.role,
    required this.status,
    required this.deviceCount,
    required this.lastSeen,
    required this.currentlyConnected,
  });

  factory TailnetUser.fromJson(Map<String, dynamic> json) => TailnetUser(
        id: _string(json['id']),
        displayName: _string(json['displayName']),
        loginName: _string(json['loginName']),
        tailnetId: _string(json['tailnetId']),
        created: _string(json['created']),
        type: _string(json['type']),
        role: _string(json['role']),
        status: _string(json['status']),
        deviceCount: _int(json['deviceCount']),
        lastSeen: _string(json['lastSeen']),
        currentlyConnected: _bool(json['currentlyConnected']),
      );

  final String id;
  final String displayName;
  final String loginName;
  final String tailnetId;
  final String created;
  final String type;
  final String role;
  final String status;
  final int deviceCount;
  final String lastSeen;
  final bool currentlyConnected;
}

class TailnetKey {
  TailnetKey({
    required this.id,
    required this.keyType,
    required this.description,
    required this.created,
    required this.updated,
    required this.expires,
    required this.revoked,
    required this.invalid,
    required this.scopes,
    required this.tags,
    required this.userId,
    required this.audience,
    required this.issuer,
    required this.subject,
  });

  factory TailnetKey.fromJson(Map<String, dynamic> json) => TailnetKey(
        id: _string(json['id']),
        keyType: _string(json['keyType']),
        description: _string(json['description']),
        created: _string(json['created']),
        updated: _string(json['updated']),
        expires: _string(json['expires']),
        revoked: _string(json['revoked']),
        invalid: _bool(json['invalid']),
        scopes: _stringList(json['scopes']),
        tags: _stringList(json['tags']),
        userId: _string(json['userId']),
        audience: _string(json['audience']),
        issuer: _string(json['issuer']),
        subject: _string(json['subject']),
      );

  final String id;
  final String keyType;
  final String description;
  final String created;
  final String updated;
  final String expires;
  final String revoked;
  final bool invalid;
  final List<String> scopes;
  final List<String> tags;
  final String userId;
  final String audience;
  final String issuer;
  final String subject;
}

class TailnetPolicyPreview {
  TailnetPolicyPreview({
    required this.requiredTags,
    required this.declaredTags,
    required this.missingTags,
    required this.tagOwnershipChecks,
    required this.declaredGroups,
    required this.missingReferencedGroups,
    required this.accessChecks,
    required this.labelTagMappings,
    required this.proposedPatch,
    required this.devicesWithUnexpectedTags,
    required this.policyETag,
    required this.policyParseError,
  });

  factory TailnetPolicyPreview.fromJson(Map<String, dynamic> json) =>
      TailnetPolicyPreview(
        requiredTags: _stringList(json['requiredTags']),
        declaredTags: _stringList(json['declaredTags']),
        missingTags: _stringList(json['missingTags']),
        tagOwnershipChecks: _list(json['tagOwnershipChecks'])
            .map((item) => TailnetPolicyTagOwnershipCheck.fromJson(
                  _jsonMap(item),
                ))
            .toList(),
        declaredGroups: _stringList(json['declaredGroups']),
        missingReferencedGroups: _stringList(json['missingReferencedGroups']),
        accessChecks: _list(json['accessChecks'])
            .map((item) => TailnetPolicyAccessCheck.fromJson(_jsonMap(item)))
            .toList(),
        labelTagMappings: _list(json['labelTagMappings'])
            .map((item) => TailnetPolicyLabelTagMapping.fromJson(
                  _jsonMap(item),
                ))
            .toList(),
        proposedPatch: TailnetPolicyPatchProposal.fromJsonOrNull(
          json['proposedPatch'],
        ),
        devicesWithUnexpectedTags: _list(json['devicesWithUnexpectedTags'])
            .map((item) => TailnetDeviceTagPreview.fromJson(_jsonMap(item)))
            .toList(),
        policyETag: _string(json['policyETag']),
        policyParseError: _string(json['policyParseError']),
      );

  final List<String> requiredTags;
  final List<String> declaredTags;
  final List<String> missingTags;
  final List<TailnetPolicyTagOwnershipCheck> tagOwnershipChecks;
  final List<String> declaredGroups;
  final List<String> missingReferencedGroups;
  final List<TailnetPolicyAccessCheck> accessChecks;
  final List<TailnetPolicyLabelTagMapping> labelTagMappings;
  final TailnetPolicyPatchProposal? proposedPatch;
  final List<TailnetDeviceTagPreview> devicesWithUnexpectedTags;
  final String policyETag;
  final String policyParseError;
}

class TailnetPolicyLabelTagMapping {
  TailnetPolicyLabelTagMapping({
    required this.labelKey,
    required this.labelValue,
    required this.tag,
    required this.declared,
    required this.assignable,
    required this.status,
    required this.description,
  });

  factory TailnetPolicyLabelTagMapping.fromJson(Map<String, dynamic> json) =>
      TailnetPolicyLabelTagMapping(
        labelKey: _string(json['labelKey']),
        labelValue: _string(json['labelValue']),
        tag: _string(json['tag']),
        declared: _bool(json['declared']),
        assignable: _bool(json['assignable']),
        status: _string(json['status']),
        description: _string(json['description']),
      );

  final String labelKey;
  final String labelValue;
  final String tag;
  final bool declared;
  final bool assignable;
  final String status;
  final String description;
}

class TailnetPolicyTagOwnershipCheck {
  TailnetPolicyTagOwnershipCheck({
    required this.tag,
    required this.owners,
    required this.declared,
    required this.explicitlyAssignable,
    required this.selfOwned,
    required this.ownedByConfiguredTag,
    required this.exactMatchRequired,
    required this.status,
  });

  factory TailnetPolicyTagOwnershipCheck.fromJson(Map<String, dynamic> json) =>
      TailnetPolicyTagOwnershipCheck(
        tag: _string(json['tag']),
        owners: _stringList(json['owners']),
        declared: _bool(json['declared']),
        explicitlyAssignable: _bool(json['explicitlyAssignable']),
        selfOwned: _bool(json['selfOwned']),
        ownedByConfiguredTag: _bool(json['ownedByConfiguredTag']),
        exactMatchRequired: _bool(json['exactMatchRequired']),
        status: _string(json['status']),
      );

  final String tag;
  final List<String> owners;
  final bool declared;
  final bool explicitlyAssignable;
  final bool selfOwned;
  final bool ownedByConfiguredTag;
  final bool exactMatchRequired;
  final String status;
}

class TailnetPolicyPatchProposal {
  TailnetPolicyPatchProposal({
    required this.hasChanges,
    required this.tagOwnerUpdates,
    required this.missingGroups,
    required this.accessRules,
    required this.hujsonSnippet,
    required this.notes,
  });

  factory TailnetPolicyPatchProposal.fromJson(Map<String, dynamic> json) =>
      TailnetPolicyPatchProposal(
        hasChanges: _bool(json['hasChanges']),
        tagOwnerUpdates: _list(json['tagOwnerUpdates'])
            .map((item) => TailnetPolicyTagOwnerProposal.fromJson(
                  _jsonMap(item),
                ))
            .toList(),
        missingGroups: _stringList(json['missingGroups']),
        accessRules: _list(json['accessRules'])
            .map((item) => TailnetPolicyAclProposal.fromJson(_jsonMap(item)))
            .toList(),
        hujsonSnippet: _string(json['hujsonSnippet']),
        notes: _stringList(json['notes']),
      );

  static TailnetPolicyPatchProposal? fromJsonOrNull(Object? value) {
    if (value == null) {
      return null;
    }
    final proposal = TailnetPolicyPatchProposal.fromJson(_jsonMap(value));
    return proposal.hasChanges ? proposal : null;
  }

  final bool hasChanges;
  final List<TailnetPolicyTagOwnerProposal> tagOwnerUpdates;
  final List<String> missingGroups;
  final List<TailnetPolicyAclProposal> accessRules;
  final String hujsonSnippet;
  final List<String> notes;
}

class TailnetPolicyTagOwnerProposal {
  TailnetPolicyTagOwnerProposal({
    required this.tag,
    required this.owners,
  });

  factory TailnetPolicyTagOwnerProposal.fromJson(Map<String, dynamic> json) =>
      TailnetPolicyTagOwnerProposal(
        tag: _string(json['tag']),
        owners: _stringList(json['owners']),
      );

  final String tag;
  final List<String> owners;
}

class TailnetPolicyAclProposal {
  TailnetPolicyAclProposal({
    required this.action,
    required this.source,
    required this.destination,
  });

  factory TailnetPolicyAclProposal.fromJson(Map<String, dynamic> json) =>
      TailnetPolicyAclProposal(
        action: _string(json['action']),
        source: _stringList(json['src']),
        destination: _stringList(json['dst']),
      );

  final String action;
  final List<String> source;
  final List<String> destination;
}

class TailnetPolicyAccessCheck {
  TailnetPolicyAccessCheck({
    required this.name,
    required this.destinationTag,
    required this.port,
    required this.allowed,
    required this.matchedBy,
    required this.matchedSources,
  });

  factory TailnetPolicyAccessCheck.fromJson(Map<String, dynamic> json) =>
      TailnetPolicyAccessCheck(
        name: _string(json['name']),
        destinationTag: _string(json['destinationTag']),
        port: _int(json['port']),
        allowed: _bool(json['allowed']),
        matchedBy: _string(json['matchedBy']),
        matchedSources: _stringList(json['matchedSources']),
      );

  final String name;
  final String destinationTag;
  final int port;
  final bool allowed;
  final String matchedBy;
  final List<String> matchedSources;
}

class TailnetDeviceTagPreview {
  TailnetDeviceTagPreview({
    required this.id,
    required this.nodeId,
    required this.name,
    required this.hostname,
    required this.tags,
    required this.unexpectedTags,
  });

  factory TailnetDeviceTagPreview.fromJson(Map<String, dynamic> json) =>
      TailnetDeviceTagPreview(
        id: _string(json['id']),
        nodeId: _string(json['nodeId']),
        name: _string(json['name']),
        hostname: _string(json['hostname']),
        tags: _stringList(json['tags']),
        unexpectedTags: _stringList(json['unexpectedTags']),
      );

  final String id;
  final String nodeId;
  final String name;
  final String hostname;
  final List<String> tags;
  final List<String> unexpectedTags;
}

class RuntimeProviderChoice {
  RuntimeProviderChoice({
    required this.id,
    required this.label,
    required this.type,
    required this.provider,
    required this.model,
    required this.baseUrl,
    required this.openAIAPI,
    required this.auth,
    required this.local,
    required this.conversationDisplay,
    required this.available,
    required this.active,
    required this.detail,
  });

  factory RuntimeProviderChoice.fromJson(Map<String, dynamic> json) {
    return RuntimeProviderChoice(
      id: _string(json['id']),
      label: _string(json['label']),
      type: _string(json['type']),
      provider: _string(json['provider']),
      model: _string(json['model']),
      baseUrl: _string(json['baseUrl']),
      openAIAPI: _string(json['openAIAPI'] ?? json['openaiAPI']),
      auth: _string(json['auth']),
      local: _bool(json['local']),
      conversationDisplay: _string(
        json['conversationDisplay'] ?? json['conversation_display'],
      ),
      available:
          json.containsKey('available') ? _bool(json['available']) : true,
      active: _bool(json['active']),
      detail: _string(json['detail']),
    );
  }

  final String id;
  final String label;
  final String type;
  final String provider;
  final String model;
  final String baseUrl;
  final String openAIAPI;
  final String auth;
  final bool local;
  final String conversationDisplay;
  final bool available;
  final bool active;
  final String detail;

  String get displayName => firstNonEmpty([label, id, provider, 'provider']);

  String get summary {
    final parts = [
      if (provider.trim().isNotEmpty) provider.trim(),
      if (model.trim().isNotEmpty) model.trim(),
      if (auth.trim().isNotEmpty) auth.trim(),
    ];
    return parts.isEmpty ? detail : parts.join(' · ');
  }

  bool get canReauthorizeOAuth {
    if (available || auth.trim().toLowerCase() != 'oauth') {
      return false;
    }
    final keys = [id, label, provider]
        .map((value) => value.trim().toLowerCase())
        .toSet();
    return keys.contains('codex') ||
        keys.contains('chatgpt') ||
        keys.contains('openai-codex') ||
        keys.contains('openai_codex');
  }

  RuntimeProviderChoice copyWith({bool? active}) {
    return RuntimeProviderChoice(
      id: id,
      label: label,
      type: type,
      provider: provider,
      model: model,
      baseUrl: baseUrl,
      openAIAPI: openAIAPI,
      auth: auth,
      local: local,
      conversationDisplay: conversationDisplay,
      available: available,
      active: active ?? this.active,
      detail: detail,
    );
  }
}

class RuntimeProviderAuthResult {
  RuntimeProviderAuthResult({
    required this.provider,
    required this.status,
    required this.path,
    required this.accountId,
    required this.expiresAt,
  });

  factory RuntimeProviderAuthResult.fromJson(Map<String, dynamic> json) {
    return RuntimeProviderAuthResult(
      provider: _string(json['provider']),
      status: _string(json['status']),
      path: _string(json['path']),
      accountId: _string(json['accountId']),
      expiresAt: _string(json['expiresAt']),
    );
  }

  final String provider;
  final String status;
  final String path;
  final String accountId;
  final String expiresAt;
}

class RuntimeProviderState {
  RuntimeProviderState({
    required this.id,
    required this.label,
    required this.provider,
    required this.model,
    required this.baseUrl,
    required this.auth,
    required this.settingsPath,
    required this.contextMax,
  });

  factory RuntimeProviderState.fromJson(Map<String, dynamic> json) {
    return RuntimeProviderState(
      id: _string(json['id']),
      label: _string(json['label']),
      provider: _string(json['provider']),
      model: _string(json['model']),
      baseUrl: _string(json['baseUrl']),
      auth: _string(json['auth']),
      settingsPath: _string(json['settingsPath']),
      contextMax: _int(json['contextMax']),
    );
  }

  final String id;
  final String label;
  final String provider;
  final String model;
  final String baseUrl;
  final String auth;
  final String settingsPath;
  final int contextMax;
}

class RuntimeProviderModelFetchRequest {
  RuntimeProviderModelFetchRequest({
    required this.id,
    required this.type,
    required this.baseUrl,
    required this.auth,
    required this.apiKeyEnv,
    required this.model,
  });

  final String id;
  final String type;
  final String baseUrl;
  final String auth;
  final String apiKeyEnv;
  final String model;

  Map<String, dynamic> toJson() => {
        'id': id.trim(),
        'type': type.trim(),
        'baseUrl': baseUrl.trim(),
        'auth': auth.trim(),
        'apiKeyEnv': apiKeyEnv.trim(),
        if (model.trim().isNotEmpty) 'model': model.trim(),
      };
}

class ProjectSuperpowerState {
  const ProjectSuperpowerState({
    required this.projectId,
    required this.active,
    required this.skill,
    this.mode = '',
    this.requirement = '',
    this.autoClearSpecGate = false,
    this.workflowStage = '',
    this.selectedSkills = const [],
    required this.status,
    required this.blocked,
    required this.nextRequired,
    required this.milestones,
    required this.availableActions,
    this.specPath = '',
    this.specCommit = '',
    this.message = '',
    this.lastError,
  });

  const ProjectSuperpowerState.inactive()
      : projectId = '',
        active = false,
        skill = '',
        mode = '',
        requirement = '',
        autoClearSpecGate = false,
        workflowStage = '',
        selectedSkills = const [],
        status = 'inactive',
        blocked = false,
        nextRequired = '',
        milestones = const {},
        availableActions = const [],
        specPath = '',
        specCommit = '',
        message = '',
        lastError = null;

  factory ProjectSuperpowerState.fromJson(Object? json) {
    final data = _jsonMap(json);
    final status = _string(data['status']);
    return ProjectSuperpowerState(
      projectId: _string(data['project_id']),
      active: data['active'] == true,
      skill: _string(data['skill']),
      mode: _string(data['mode']),
      requirement: _string(data['requirement']),
      autoClearSpecGate: data['auto_clear_spec_gate'] == true,
      workflowStage: _string(data['workflow_stage']),
      selectedSkills: _list(data['selected_skills']).map(_string).toList(),
      status: status.isEmpty ? 'inactive' : status,
      blocked: data['blocked'] == true,
      nextRequired: _string(data['next_required']),
      milestones: {
        for (final entry in _jsonMap(data['milestones']).entries)
          entry.key: entry.value == true,
      },
      availableActions: _list(data['available_actions'])
          .map((item) => SuperpowerActionItem.fromJson(item))
          .toList(),
      specPath: _string(data['spec_path']),
      specCommit: _string(data['spec_commit']),
      message: _string(data['message']),
      lastError: data['last_error'] == null
          ? null
          : SuperpowerValidationError.fromJson(data['last_error']),
    );
  }

  final String projectId;
  final bool active;
  final String skill;
  final String mode;
  final String requirement;
  final bool autoClearSpecGate;
  final String workflowStage;
  final List<String> selectedSkills;
  final String status;
  final bool blocked;
  final String nextRequired;
  final Map<String, bool> milestones;
  final List<SuperpowerActionItem> availableActions;
  final String specPath;
  final String specCommit;
  final String message;
  final SuperpowerValidationError? lastError;

  ProjectSuperpowerState copyWith({
    String? projectId,
    bool? active,
    String? skill,
    String? mode,
    String? requirement,
    bool? autoClearSpecGate,
    String? workflowStage,
    List<String>? selectedSkills,
    String? status,
    bool? blocked,
    String? nextRequired,
    Map<String, bool>? milestones,
    List<SuperpowerActionItem>? availableActions,
    String? specPath,
    String? specCommit,
    String? message,
    SuperpowerValidationError? lastError,
    bool clearLastError = false,
  }) {
    return ProjectSuperpowerState(
      projectId: projectId ?? this.projectId,
      active: active ?? this.active,
      skill: skill ?? this.skill,
      mode: mode ?? this.mode,
      requirement: requirement ?? this.requirement,
      autoClearSpecGate: autoClearSpecGate ?? this.autoClearSpecGate,
      workflowStage: workflowStage ?? this.workflowStage,
      selectedSkills: selectedSkills ?? this.selectedSkills,
      status: status ?? this.status,
      blocked: blocked ?? this.blocked,
      nextRequired: nextRequired ?? this.nextRequired,
      milestones: milestones ?? this.milestones,
      availableActions: availableActions ?? this.availableActions,
      specPath: specPath ?? this.specPath,
      specCommit: specCommit ?? this.specCommit,
      message: message ?? this.message,
      lastError: clearLastError ? null : lastError ?? this.lastError,
    );
  }

  bool get isTransformer => mode == 'transformer';

  ProjectSuperpowerState withError(SuperpowerValidationError error) {
    return copyWith(lastError: error);
  }

  ProjectSuperpowerState withoutError() {
    return copyWith(clearLastError: true);
  }
}

class SuperpowerActionItem {
  const SuperpowerActionItem({
    required this.id,
    required this.label,
    this.skill = '',
    this.description = '',
  });

  factory SuperpowerActionItem.fromJson(Object? json) {
    final data = _jsonMap(json);
    return SuperpowerActionItem(
      id: _string(data['id']),
      label: _string(data['label']),
      skill: _string(data['skill']),
      description: _string(data['description']),
    );
  }

  final String id;
  final String label;
  final String skill;
  final String description;
}

class SuperpowerValidationError {
  const SuperpowerValidationError({
    required this.code,
    required this.message,
    this.milestone = '',
    this.nextRequired = '',
    this.missingPrerequisites = const [],
  });

  factory SuperpowerValidationError.fromJson(Object? json) {
    final data = _jsonMap(json);
    return SuperpowerValidationError(
      code: _string(data['code']),
      message: _string(data['message']),
      milestone: _string(data['milestone']),
      nextRequired: _string(data['next_required']),
      missingPrerequisites: _list(data['missing_prerequisites'])
          .map(_string)
          .where((value) => value.isNotEmpty)
          .toList(),
    );
  }

  final String code;
  final String message;
  final String milestone;
  final String nextRequired;
  final List<String> missingPrerequisites;
}

class ProjectSuperpowerStreamEvent {
  const ProjectSuperpowerStreamEvent({
    required this.type,
    required this.projectId,
    required this.connected,
    this.state,
  });

  factory ProjectSuperpowerStreamEvent.fromSseFrame(String frame) {
    final eventLine = frame
        .split('\n')
        .firstWhere((line) => line.startsWith('event:'), orElse: () => '');
    final eventType =
        eventLine.startsWith('event:') ? eventLine.substring(6).trim() : '';
    final dataLines = frame
        .split('\n')
        .where((line) => line.startsWith('data:'))
        .map((line) => line.substring(5).trim())
        .join('\n');
    if (dataLines.isEmpty) {
      return ProjectSuperpowerStreamEvent(
        type: eventType,
        projectId: '',
        connected: eventType == 'ready',
      );
    }
    final decoded = _jsonMap(jsonDecode(dataLines));
    final stateJson = decoded['state'];
    return ProjectSuperpowerStreamEvent(
      type: _string(decoded['type']).isEmpty
          ? eventType
          : _string(decoded['type']),
      projectId: _string(decoded['project_id']),
      connected: true,
      state:
          stateJson == null ? null : ProjectSuperpowerState.fromJson(stateJson),
    );
  }

  final String type;
  final String projectId;
  final bool connected;
  final ProjectSuperpowerState? state;
}

ProjectSuperpowerState applySuperpowerRestState(
  ProjectSuperpowerState previous,
  ProjectSuperpowerState next,
) {
  return next.withoutError();
}

ProjectSuperpowerState preserveSuperpowerStateOnFailure(
  ProjectSuperpowerState previous, {
  required String code,
  required String message,
}) {
  return previous.withError(SuperpowerValidationError(
    code: code,
    message: message,
  ));
}

bool shouldMarkSuperpowerStreamConnected(ProjectSuperpowerStreamEvent event) {
  return event.connected || event.state != null || event.type.trim().isNotEmpty;
}

bool shouldOpenSuperpowerTabForState(ProjectSuperpowerState state) {
  return state.active;
}

String superpowerStatusLabel(String status) {
  switch (status) {
    case 'active':
      return 'Active';
    case 'awaiting_user_review':
      return 'Awaiting review';
    case 'cleared':
      return 'Cleared';
    default:
      return 'Inactive';
  }
}

bool canRequestSuperpowerMilestone(
  ProjectSuperpowerState state,
  String milestone,
) {
  return state.nextRequired == milestone &&
      (!state.milestones.containsKey(milestone) ||
          state.milestones[milestone] == false);
}

ProjectSuperpowerState projectSuperpowerStateFromRuntimeStatus(
  RuntimeSuperpowerStatus status, {
  required String projectId,
}) {
  if (!status.active) {
    return const ProjectSuperpowerState.inactive();
  }
  return ProjectSuperpowerState(
    projectId: projectId.trim(),
    active: status.active,
    skill: status.skill,
    mode: status.mode,
    requirement: status.requirement,
    autoClearSpecGate: status.autoClearSpecGate,
    workflowStage: status.workflowStage,
    selectedSkills: status.selectedSkills,
    status: status.status.trim().isEmpty ? 'active' : status.status,
    blocked: status.blocked,
    nextRequired: status.nextRequired,
    milestones: status.milestones,
    availableActions: const [],
    specPath: status.specPath,
    specCommit: status.specCommit,
    message: status.message,
  );
}

class RuntimeSuperpowerStatus {
  const RuntimeSuperpowerStatus({
    required this.active,
    required this.skill,
    required this.mode,
    required this.requirement,
    required this.autoClearSpecGate,
    required this.workflowStage,
    required this.gate,
    required this.status,
    required this.nextRequired,
    required this.blocked,
    required this.specPath,
    required this.specCommit,
    required this.message,
    this.milestones = const {},
    this.selectedSkills = const [],
  });

  const RuntimeSuperpowerStatus.inactive()
      : active = false,
        skill = '',
        mode = '',
        requirement = '',
        autoClearSpecGate = false,
        workflowStage = '',
        gate = '',
        status = 'inactive',
        nextRequired = '',
        blocked = false,
        specPath = '',
        specCommit = '',
        message = '',
        milestones = const {},
        selectedSkills = const [];

  factory RuntimeSuperpowerStatus.fromJson(Object? json) {
    if (json is! Map) {
      return const RuntimeSuperpowerStatus.inactive();
    }
    return RuntimeSuperpowerStatus(
      active: json['active'] == true,
      skill: _string(json['skill']),
      mode: _string(json['mode']),
      requirement: _string(json['requirement']),
      autoClearSpecGate: json['auto_clear_spec_gate'] == true,
      workflowStage: _string(json['workflow_stage']),
      gate: _string(json['gate']),
      status: _string(json['status'], fallback: 'inactive'),
      nextRequired: _string(json['next_required']),
      blocked: json['blocked'] == true,
      specPath: _string(json['spec_path']),
      specCommit: _string(json['spec_commit']),
      message: _string(json['message']),
      milestones: {
        for (final entry in _jsonMap(json['milestones']).entries)
          entry.key: entry.value == true,
      },
      selectedSkills: _list(json['selected_skills']).map(_string).toList(),
    );
  }

  final bool active;
  final String skill;
  final String mode;
  final String requirement;
  final bool autoClearSpecGate;
  final String workflowStage;
  final String gate;
  final String status;
  final String nextRequired;
  final bool blocked;
  final String specPath;
  final String specCommit;
  final String message;
  final Map<String, bool> milestones;
  final List<String> selectedSkills;

  String get label {
    if (!active) {
      return 'Superpower inactive';
    }
    final stateLabel = switch (status) {
      'awaiting_user_review' => 'awaiting user review',
      'cleared' => 'cleared',
      _ => 'gate active',
    };
    final name = skill.trim().isEmpty ? 'Superpower' : skill.trim();
    if (mode == 'transformer') {
      return '$name · transformer · $stateLabel';
    }
    return '$name · $stateLabel';
  }
}

class RuntimeSession {
  RuntimeSession({
    required this.model,
    required this.provider,
    required this.sessionId,
    required this.autosavePath,
    this.sessionBackend = '',
    this.sessionUri = '',
    required this.permissionMode,
    required this.cwd,
    required this.providerHealth,
    required this.providerError,
    required this.contextUsed,
    required this.contextMax,
    RuntimeSuperpowerStatus? superpower,
  }) : superpower = superpower ?? const RuntimeSuperpowerStatus.inactive();

  factory RuntimeSession.fromJson(Map<String, dynamic> json) {
    return RuntimeSession(
      model: _string(json['model']),
      provider: _string(json['provider']),
      sessionId: _string(json['sessionId']),
      autosavePath: _string(json['autosavePath']),
      sessionBackend: _string(json['sessionBackend']),
      sessionUri: _string(json['sessionUri']),
      permissionMode: normalizePermissionMode(_string(
        json['permissionMode'],
        fallback: tcPermissionModeDangerFullAccess,
      )),
      cwd: _string(json['cwd']),
      providerHealth: _string(json['providerHealth']),
      providerError: _string(json['providerError']),
      contextUsed: _int(json['contextUsed']),
      contextMax: _int(json['contextMax']),
      superpower: RuntimeSuperpowerStatus.fromJson(json['superpower']),
    );
  }

  final String model;
  final String provider;
  final String sessionId;
  final String autosavePath;
  final String sessionBackend;
  final String sessionUri;
  final String permissionMode;
  final String cwd;
  final String providerHealth;
  final String providerError;
  final int contextUsed;
  final int contextMax;
  final RuntimeSuperpowerStatus superpower;

  RuntimeSession copyWith({
    String? model,
    String? provider,
    int? contextMax,
    String? permissionMode,
    String? sessionBackend,
    String? sessionUri,
    RuntimeSuperpowerStatus? superpower,
  }) {
    return RuntimeSession(
      model: model ?? this.model,
      provider: provider ?? this.provider,
      sessionId: sessionId,
      autosavePath: autosavePath,
      sessionBackend: sessionBackend ?? this.sessionBackend,
      sessionUri: sessionUri ?? this.sessionUri,
      permissionMode: permissionMode ?? this.permissionMode,
      cwd: cwd,
      providerHealth: providerHealth,
      providerError: providerError,
      contextUsed: contextUsed,
      contextMax: contextMax ?? this.contextMax,
      superpower: superpower ?? this.superpower,
    );
  }
}

class ConversationSummary {
  ConversationSummary({
    required this.chatId,
    required this.title,
    this.workspacePath = '',
    this.preview = '',
    this.turnCount = 0,
    this.userCount = 0,
    this.assistantCount = 0,
    this.messageCount = 0,
    this.toolCount = 0,
    this.active = false,
    this.running = false,
    this.waiting = false,
    this.status = '',
    this.modelRoute = ChatModelRoute.empty,
    this.hydrated = false,
    DateTime? createdAt,
    DateTime? updatedAt,
  })  : createdAt = createdAt ?? updatedAt ?? DateTime.now(),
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
      final text = message.text;
      final hasText = text.trim().isNotEmpty;
      if (message.role == MessageRole.user) {
        userCount += 1;
        if (!titleResolved && hasText) {
          title = previewText(text, max: 72);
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
        if (message.tools.values.any((tool) => tool.running)) {
          hasRunningTool = true;
        }
      }
    }
    return ConversationSummary(
      chatId: chat.id,
      title: title,
      workspacePath: chat.workspacePath,
      preview: preview,
      turnCount: userCount,
      userCount: userCount,
      assistantCount: assistantCount,
      messageCount: userCount + assistantCount,
      toolCount: toolCount,
      active: active,
      running: chat.hasLiveWork ||
          (hasRunningTool && !isTerminalConversationStatus(chat.status)),
      waiting: chat.status == 'waiting',
      status: chat.status,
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
  final ChatModelRoute modelRoute;
  final bool hydrated;
  final DateTime createdAt;
  final DateTime updatedAt;

  ConversationSummary copyWith({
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
    ChatModelRoute? modelRoute,
    bool? hydrated,
    DateTime? createdAt,
    DateTime? updatedAt,
  }) {
    return ConversationSummary(
      chatId: chatId,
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
    return copyWith(preview: nextPreview, updatedAt: DateTime.now());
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
      before.toolCount != after.toolCount;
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
    );
  }

  final ChatConversation chat;
  final String hydratedThrough;
  final int hydratedThroughSeq;
  final DateTime lastAccessedAt;

  ConversationDetail markAccessed() {
    return ConversationDetail(
      chat: chat,
      hydratedThrough: hydratedThrough,
      hydratedThroughSeq: hydratedThroughSeq,
      lastAccessedAt: DateTime.now(),
    );
  }
}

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

  ConversationDetail? detailFor(String chatId) => _details[chatId];

  ConversationSummary? summaryFor(String chatId) => summaries[chatId];

  void upsertSummary(ConversationSummary summary) {
    summaries[summary.chatId] = summary;
  }

  void activateHydrated(ChatConversation chat) {
    activeChatId = chat.id;
    _details[chat.id] = ConversationDetail(chat: chat);
    final previousUpdatedAt = summaries[chat.id]?.updatedAt;
    summaries[chat.id] = ConversationSummary.fromChat(chat, active: true)
        .copyWith(hydrated: true, updatedAt: previousUpdatedAt);
    _markInactiveSummaries();
    _compactInactiveDetailsIfNeeded();
  }

  void hydrate(ConversationDetail detail) {
    activeChatId = detail.chat.id;
    _details[detail.chat.id] = detail.markAccessed();
    final previousUpdatedAt = summaries[detail.chat.id]?.updatedAt;
    summaries[detail.chat.id] = ConversationSummary.fromChat(
      detail.chat,
      active: true,
    ).copyWith(hydrated: true, updatedAt: previousUpdatedAt);
    _markInactiveSummaries();
    _compactInactiveDetailsIfNeeded();
  }

  void cacheHydratedDetail(ConversationDetail detail) {
    final chatId = detail.chat.id;
    _details[chatId] = detail.markAccessed();
    final previousUpdatedAt = summaries[chatId]?.updatedAt;
    summaries[chatId] = ConversationSummary.fromChat(
      detail.chat,
      active: chatId == activeChatId,
    ).copyWith(hydrated: true, updatedAt: previousUpdatedAt);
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
    this.activeChatId = activeChatId;
    _compactInactiveDetailsIfNeeded();
  }

  void setProtectedDetails(Set<String> chatIds) {
    _protectedDetailIds
      ..clear()
      ..addAll(chatIds.map((chatId) => chatId.trim()).where(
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
    final current = summaries[chatId] ??
        ConversationSummary(chatId: chatId, title: 'Chat history');
    summaries[chatId] = current.applyBackgroundText(text).copyWith(
          running: running ?? true,
          waiting: waiting ?? current.waiting,
          status: status ?? current.status,
          active: active ?? chatId == activeChatId,
          hydrated: hydrated ?? _details.containsKey(chatId),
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

  void compact(String chatId) {
    if (chatId == activeChatId || _isProtectedDetail(chatId)) {
      return;
    }
    final removed = _details.remove(chatId) != null;
    if (removed) {
      _detailEvictionCount += 1;
    }
    final summary = summaries[chatId];
    if (summary != null) {
      summaries[chatId] = summary.copyWith(hydrated: false, active: false);
    }
  }

  void remove(String chatId) {
    _details.remove(chatId);
    summaries.remove(chatId);
    if (activeChatId == chatId) {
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
    for (final entry in summaries.entries.toList()) {
      if (entry.key != activeChatId && entry.value.active) {
        summaries[entry.key] = entry.value.copyWith(active: false);
      }
    }
  }

  void _compactInactiveDetailsIfNeeded() {
    final evictableInactive = _details.values
        .where((detail) =>
            detail.chat.id != activeChatId &&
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
    if (_protectedDetailIds.contains(chatId)) {
      return true;
    }
    final detail = _details[chatId];
    final chat = detail?.chat;
    final summary = summaries[chatId];
    if (chat != null) {
      if (chat.busy || chat.queuedInputs.isNotEmpty) {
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

class ProjectChatHistoryItem {
  ProjectChatHistoryItem({
    required this.chatId,
    required this.title,
    required this.preview,
    required this.turnCount,
    required this.userCount,
    required this.assistantCount,
    required this.messageCount,
    required this.active,
    required this.running,
    required this.status,
    this.modelRoute = ChatModelRoute.empty,
    DateTime? createdAt,
    DateTime? updatedAt,
  })  : createdAt = createdAt ?? updatedAt ?? DateTime.now(),
        updatedAt = updatedAt ?? createdAt ?? DateTime.now();

  factory ProjectChatHistoryItem.fromJson(Map<String, dynamic> json) {
    final chatId = _string(json['chatId']);
    final rawTitle = _string(json['title']);
    final preview = _string(json['preview']);
    return ProjectChatHistoryItem(
      chatId: chatId,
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
      running: _bool(json['running']),
      status: _string(json['status']),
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
      chatId: chat.id,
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
      running: chat.hasLiveWork,
      status: chat.status,
      modelRoute: chat.modelRoute,
      createdAt: chat.createdAt,
      updatedAt: chat.updatedAt,
    );
  }

  factory ProjectChatHistoryItem.fromSummary(ConversationSummary summary) {
    final rawTitle =
        summary.title.trim().isEmpty ? 'Chat history' : summary.title;
    return ProjectChatHistoryItem(
      chatId: summary.chatId,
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
      running: summary.running,
      status: summary.status,
      modelRoute: summary.modelRoute,
      createdAt: summary.createdAt,
      updatedAt: summary.updatedAt,
    );
  }

  final String chatId;
  final String title;
  final String preview;
  final int turnCount;
  final int userCount;
  final int assistantCount;
  final int messageCount;
  final bool active;
  final bool running;
  final String status;
  final ChatModelRoute modelRoute;
  final DateTime createdAt;
  final DateTime updatedAt;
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

class ProjectChatConversation {
  ProjectChatConversation({
    required this.chatId,
    required this.title,
    required this.messages,
    this.activeSkills = const [],
    this.modelRoute = ChatModelRoute.empty,
    this.loadedThrough = '',
    this.loadedThroughSeq = 0,
  });

  factory ProjectChatConversation.fromJson(Map<String, dynamic> json) {
    final chatId = _string(json['chatId']);
    final messages = _list(json['messages'])
        .map((item) => ProjectChatMessage.fromJson(_jsonMap(item)))
        .where((message) => message.text.trim().isNotEmpty)
        .toList();
    final rawTitle = _string(json['title'], fallback: 'Chat history');
    final fallbackTitle = messages
        .firstWhere(
          (message) => message.role.trim().toLowerCase() == 'user',
          orElse: () => messages.isEmpty
              ? ProjectChatMessage(role: '', text: '')
              : messages.first,
        )
        .text;
    return ProjectChatConversation(
      chatId: chatId,
      title: chatHistoryDisplayTitle(
        _isIdentifierHistoryTitle(rawTitle, chatId) ? '' : rawTitle,
        fallback: fallbackTitle,
      ),
      messages: messages,
      activeSkills: _list(json['activeSkills'] ?? json['active_skills'])
          .map((item) => ActiveSkillRef.fromJson(_jsonMap(item)))
          .where((skill) => skill.id.trim().isNotEmpty)
          .toList(),
      modelRoute: ChatModelRoute.fromJson(json),
      loadedThrough: _string(json['loadedThrough']),
      loadedThroughSeq:
          _int(json['loadedThroughSeq'] ?? json['loaded_through_seq']),
    );
  }

  final String chatId;
  final String title;
  final List<ProjectChatMessage> messages;
  final List<ActiveSkillRef> activeSkills;
  final ChatModelRoute modelRoute;
  final String loadedThrough;
  final int loadedThroughSeq;

  ChatConversation toChatConversation({
    RuntimeContext? context,
    String workspacePath = '',
  }) {
    final chat = ChatConversation(
      id: chatId,
      title: title.trim().isEmpty ? 'Chat history' : title.trim(),
      workspacePath: workspacePath,
      context: context,
      modelRoute: modelRoute,
      activeSkills: activeSkills,
      createdAt: messages.isEmpty ? null : messages.first.createdAt,
    );
    var superpowerBootstrapped = false;
    for (final message in messages) {
      chat.messages.add(message.toChatMessage());
      if (_messageBootstrapsSuperpower(message)) {
        superpowerBootstrapped = true;
      }
    }
    chat.superpowerBootstrapped = superpowerBootstrapped;
    return chat;
  }
}

bool _messageBootstrapsSuperpower(ProjectChatMessage message) {
  if (message.role.trim().toLowerCase() != 'user') {
    return false;
  }
  final text = message.text.trim();
  return isSuperpowerSlashPrompt(text) || text.startsWith('superpower: "');
}

class ProjectChatMessage {
  ProjectChatMessage({
    required this.role,
    required this.text,
    DateTime? createdAt,
    List<ChatAttachment> attachments = const [],
  })  : createdAt = createdAt ?? DateTime.now(),
        attachments = List<ChatAttachment>.unmodifiable(attachments);

  factory ProjectChatMessage.fromJson(Map<String, dynamic> json) {
    return ProjectChatMessage(
      role: _string(json['role'], fallback: 'assistant'),
      text: _string(json['text']),
      createdAt: _dateTime(json['createdAt'] ?? json['created_at']),
      attachments: _list(json['attachments'])
          .map((item) => ChatAttachment.fromJson(_jsonMap(item)))
          .where((attachment) =>
              attachment.isPlugin || attachment.path.trim().isNotEmpty)
          .toList(),
    );
  }

  final String role;
  final String text;
  final DateTime createdAt;
  final List<ChatAttachment> attachments;

  ChatMessage toChatMessage() {
    if (role.trim().toLowerCase() == 'user') {
      return ChatMessage.user(
        text,
        startedAt: createdAt,
        attachments: attachments,
      );
    }
    return ChatMessage.assistant(text, startedAt: createdAt);
  }
}

class SkillCatalogEntry {
  const SkillCatalogEntry({
    required this.id,
    required this.name,
    required this.slug,
    required this.source,
    required this.format,
    required this.editable,
    required this.readOnly,
    this.description = '',
    this.origin = '',
    this.path = '',
    this.warning = '',
  });

  factory SkillCatalogEntry.fromJson(Map<String, dynamic> json) {
    return SkillCatalogEntry(
      id: _string(json['id']),
      name: _string(json['name'], fallback: _string(json['slug'])),
      slug: _string(json['slug']),
      description: _string(json['description']),
      source: _string(json['source']),
      origin: _string(json['origin']),
      format: _string(json['format']),
      path: _string(json['path']),
      editable: _bool(json['editable']),
      readOnly: _bool(json['readOnly'] ?? json['read_only']),
      warning: _string(json['warning']),
    );
  }

  final String id;
  final String name;
  final String slug;
  final String description;
  final String source;
  final String origin;
  final String format;
  final String path;
  final bool editable;
  final bool readOnly;
  final String warning;

  String get sourceLabel {
    switch (source.trim().toLowerCase()) {
      case 'project':
        return 'Project';
      case 'user':
        return 'User';
      case 'bundled':
        return 'Bundled';
      case 'plugin':
        return 'Plugin';
      case 'compatibility':
        return 'Compatibility';
      default:
        return source.trim().isEmpty ? 'Skill' : source.trim();
    }
  }

  ActiveSkillRef toActiveRef({bool primary = false}) {
    return ActiveSkillRef(
      id: id,
      name: name,
      source: source,
      path: path,
      primary: primary,
    );
  }
}

class SkillDetail extends SkillCatalogEntry {
  const SkillDetail({
    required super.id,
    required super.name,
    required super.slug,
    required super.source,
    required super.format,
    required super.editable,
    required super.readOnly,
    required this.markdown,
    super.description,
    super.origin,
    super.path,
    super.warning,
  });

  factory SkillDetail.fromJson(Map<String, dynamic> json) {
    return SkillDetail(
      id: _string(json['id']),
      name: _string(json['name'], fallback: _string(json['slug'])),
      slug: _string(json['slug']),
      description: _string(json['description']),
      source: _string(json['source']),
      origin: _string(json['origin']),
      format: _string(json['format']),
      path: _string(json['path']),
      editable: _bool(json['editable']),
      readOnly: _bool(json['readOnly'] ?? json['read_only']),
      warning: _string(json['warning']),
      markdown: _string(json['markdown']),
    );
  }

  final String markdown;
}

class ActiveSkillRef {
  const ActiveSkillRef({
    required this.id,
    required this.name,
    required this.source,
    this.path = '',
    this.primary = false,
  });

  factory ActiveSkillRef.fromJson(Map<String, dynamic> json) {
    return ActiveSkillRef(
      id: _string(json['id']),
      name: _string(json['name']),
      source: _string(json['source']),
      path: _string(json['path']),
      primary: _bool(json['primary']),
    );
  }

  final String id;
  final String name;
  final String source;
  final String path;
  final bool primary;

  Map<String, dynamic> toJson() => {
        'id': id,
        'name': name,
        'source': source,
        if (path.trim().isNotEmpty) 'path': path,
        'primary': primary,
      };
}

class SkillDoctorResult {
  const SkillDoctorResult({
    required this.cwd,
    required this.installRoot,
    required this.skillCount,
    this.roots = const [],
    this.checks = const [],
  });

  factory SkillDoctorResult.fromJson(Map<String, dynamic> json) {
    return SkillDoctorResult(
      cwd: _string(json['cwd']),
      installRoot: _string(json['installRoot'] ?? json['install_root']),
      skillCount: _int(json['skillCount'] ?? json['skill_count']),
      roots: _list(json['roots'])
          .map((item) => SkillDoctorRoot.fromJson(_jsonMap(item)))
          .toList(),
      checks: _list(json['checks'])
          .map((item) => SkillDoctorCheck.fromJson(_jsonMap(item)))
          .toList(),
    );
  }

  final String cwd;
  final String installRoot;
  final int skillCount;
  final List<SkillDoctorRoot> roots;
  final List<SkillDoctorCheck> checks;
}

class SkillDoctorRoot {
  const SkillDoctorRoot({
    required this.path,
    required this.origin,
    required this.format,
    required this.project,
  });

  factory SkillDoctorRoot.fromJson(Map<String, dynamic> json) {
    return SkillDoctorRoot(
      path: _string(json['path']),
      origin: _string(json['origin']),
      format: _string(json['format']),
      project: _bool(json['project']),
    );
  }

  final String path;
  final String origin;
  final String format;
  final bool project;
}

class SkillDoctorCheck {
  const SkillDoctorCheck({
    required this.name,
    required this.status,
    required this.message,
    this.detail = '',
  });

  factory SkillDoctorCheck.fromJson(Map<String, dynamic> json) {
    return SkillDoctorCheck(
      name: _string(json['name']),
      status: _string(json['status']),
      message: _string(json['message']),
      detail: _string(json['detail']),
    );
  }

  final String name;
  final String status;
  final String message;
  final String detail;
}

class SkillMarketplaceCatalog {
  const SkillMarketplaceCatalog({
    required this.repository,
    required this.ref,
    required this.source,
    this.bundles = const [],
    this.skills = const [],
    this.warnings = const [],
  });

  factory SkillMarketplaceCatalog.fromJson(Map<String, dynamic> json) {
    return SkillMarketplaceCatalog(
      repository: _string(json['repository']),
      ref: _string(json['ref']),
      source: _string(json['source']),
      bundles: _list(json['bundles'])
          .map((item) => SkillMarketplaceBundle.fromJson(_jsonMap(item)))
          .toList(),
      skills: _list(json['skills'])
          .map((item) => SkillMarketplaceEntry.fromJson(_jsonMap(item)))
          .toList(),
      warnings: _stringList(json['warnings']),
    );
  }

  final String repository;
  final String ref;
  final String source;
  final List<SkillMarketplaceBundle> bundles;
  final List<SkillMarketplaceEntry> skills;
  final List<String> warnings;
}

class SkillMarketplaceBundle {
  const SkillMarketplaceBundle({
    required this.name,
    this.description = '',
    this.source = '',
    this.strict = false,
    this.skills = const [],
  });

  factory SkillMarketplaceBundle.fromJson(Map<String, dynamic> json) {
    return SkillMarketplaceBundle(
      name: _string(json['name']),
      description: _string(json['description']),
      source: _string(json['source']),
      strict: _bool(json['strict']),
      skills: _stringList(json['skills']),
    );
  }

  final String name;
  final String description;
  final String source;
  final bool strict;
  final List<String> skills;
}

class SkillMarketplaceEntry {
  const SkillMarketplaceEntry({
    required this.id,
    required this.name,
    required this.slug,
    required this.repository,
    required this.ref,
    required this.path,
    this.description = '',
    this.bundle = '',
    this.license = '',
    this.hasScripts = false,
    this.hasAssets = false,
    this.warnings = const [],
  });

  factory SkillMarketplaceEntry.fromJson(Map<String, dynamic> json) {
    return SkillMarketplaceEntry(
      id: _string(json['id']),
      name: _string(json['name']),
      slug: _string(json['slug']),
      description: _string(json['description']),
      repository: _string(json['repository']),
      ref: _string(json['ref']),
      path: _string(json['path']),
      bundle: _string(json['bundle']),
      license: _string(json['license']),
      hasScripts: _bool(json['hasScripts'] ?? json['has_scripts']),
      hasAssets: _bool(json['hasAssets'] ?? json['has_assets']),
      warnings: _stringList(json['warnings']),
    );
  }

  final String id;
  final String name;
  final String slug;
  final String description;
  final String repository;
  final String ref;
  final String path;
  final String bundle;
  final String license;
  final bool hasScripts;
  final bool hasAssets;
  final List<String> warnings;

  String get displayName => name.trim().isEmpty ? slug : name;
}

class SkillMarketplaceInstallResult {
  const SkillMarketplaceInstallResult({
    this.installed = const [],
    this.warnings = const [],
  });

  factory SkillMarketplaceInstallResult.fromJson(Map<String, dynamic> json) {
    return SkillMarketplaceInstallResult(
      installed: _list(json['installed'])
          .map((item) => SkillCatalogEntry.fromJson(_jsonMap(item)))
          .toList(),
      warnings: _stringList(json['warnings']),
    );
  }

  final List<SkillCatalogEntry> installed;
  final List<String> warnings;
}

class McpAuthDiagnostic {
  const McpAuthDiagnostic({
    required this.configured,
    required this.source,
    required this.header,
    required this.redacted,
    required this.required,
    required this.message,
  });

  factory McpAuthDiagnostic.fromJson(Map<String, dynamic> json) =>
      McpAuthDiagnostic(
        configured: _bool(json['configured']),
        source: _string(json['source']),
        header: _string(json['header']),
        redacted: _bool(json['redacted']),
        required: _bool(json['required']),
        message: _string(json['message']),
      );

  static const empty = McpAuthDiagnostic(
    configured: false,
    source: '',
    header: '',
    redacted: false,
    required: false,
    message: '',
  );

  final bool configured;
  final String source;
  final String header;
  final bool redacted;
  final bool required;
  final String message;
}

class McpNextAction {
  const McpNextAction({
    required this.kind,
    required this.label,
    required this.command,
    required this.envVar,
    required this.url,
    required this.message,
  });

  factory McpNextAction.fromJson(Map<String, dynamic> json) => McpNextAction(
        kind: _string(json['kind']),
        label: _string(json['label']),
        command: _string(json['command']),
        envVar: _string(json['envVar']),
        url: _string(json['url']),
        message: _string(json['message']),
      );

  static const empty = McpNextAction(
    kind: '',
    label: '',
    command: '',
    envVar: '',
    url: '',
    message: '',
  );

  final String kind;
  final String label;
  final String command;
  final String envVar;
  final String url;
  final String message;
}

class McpReadinessDiagnostic {
  const McpReadinessDiagnostic({
    required this.serverName,
    required this.ready,
    required this.state,
    required this.phase,
    required this.transport,
    required this.auth,
    required this.toolCount,
    required this.promptCount,
    required this.resourceCount,
    required this.restartCount,
    required this.lastError,
    required this.reason,
    required this.unsupported,
    required this.previousState,
    required this.previousPhase,
    required this.previousError,
    required this.nextAction,
  });

  factory McpReadinessDiagnostic.fromJson(Map<String, dynamic> json) =>
      McpReadinessDiagnostic(
        serverName: _string(json['server']),
        ready: _bool(json['ready']),
        state: _string(json['state']),
        phase: _string(json['phase']),
        transport: _string(json['transport']),
        auth: McpAuthDiagnostic.fromJson(_jsonMap(json['auth'])),
        toolCount: _int(json['toolCount']),
        promptCount: _int(json['promptCount']),
        resourceCount: _int(json['resourceCount']),
        restartCount: _int(json['restartCount']),
        lastError: _string(json['lastError']),
        reason: _string(json['reason']),
        unsupported: _bool(json['unsupported']),
        previousState: _string(json['previousState']),
        previousPhase: _string(json['previousPhase']),
        previousError: _string(json['previousError']),
        nextAction: json['nextAction'] == null
            ? McpNextAction.empty
            : McpNextAction.fromJson(_jsonMap(json['nextAction'])),
      );

  final String serverName;
  final bool ready;
  final String state;
  final String phase;
  final String transport;
  final McpAuthDiagnostic auth;
  final int toolCount;
  final int promptCount;
  final int resourceCount;
  final int restartCount;
  final String lastError;
  final String reason;
  final bool unsupported;
  final String previousState;
  final String previousPhase;
  final String previousError;
  final McpNextAction nextAction;

  bool get hasNextAction =>
      nextAction.kind.trim().isNotEmpty ||
      nextAction.label.trim().isNotEmpty ||
      nextAction.message.trim().isNotEmpty;
}

class McpDoctorResponse {
  const McpDoctorResponse({
    required this.ready,
    required this.serverCount,
    required this.readyCount,
    required this.blockedCount,
    required this.degradedCount,
    required this.servers,
  });

  factory McpDoctorResponse.fromJson(Map<String, dynamic> json) =>
      McpDoctorResponse(
        ready: _bool(json['ready']),
        serverCount: _int(json['serverCount']),
        readyCount: _int(json['readyCount']),
        blockedCount: _int(json['blockedCount']),
        degradedCount: _int(json['degradedCount']),
        servers: _list(json['servers'])
            .map((item) => McpReadinessDiagnostic.fromJson(_jsonMap(item)))
            .toList(),
      );

  static const empty = McpDoctorResponse(
    ready: false,
    serverCount: 0,
    readyCount: 0,
    blockedCount: 0,
    degradedCount: 0,
    servers: [],
  );

  final bool ready;
  final int serverCount;
  final int readyCount;
  final int blockedCount;
  final int degradedCount;
  final List<McpReadinessDiagnostic> servers;

  McpReadinessDiagnostic? diagnosticFor(McpProviderItem provider) {
    final names = {
      provider.runtimeName.trim(),
      provider.declaredName.trim(),
      provider.id.trim(),
    }..remove('');
    for (final diagnostic in servers) {
      if (names.contains(diagnostic.serverName.trim())) {
        return diagnostic;
      }
    }
    return null;
  }
}

class McpProvidersResponse {
  const McpProvidersResponse({
    required this.providers,
    required this.failures,
  });

  factory McpProvidersResponse.fromJson(Map<String, dynamic> json) =>
      McpProvidersResponse(
        providers: _list(json['providers'])
            .map((item) => McpProviderItem.fromJson(_jsonMap(item)))
            .toList(),
        failures: _list(json['failures'])
            .map((item) => McpProviderFailure.fromJson(_jsonMap(item)))
            .toList(),
      );

  final List<McpProviderItem> providers;
  final List<McpProviderFailure> failures;
}

class McpProviderDetailResponse {
  const McpProviderDetailResponse({required this.provider});

  factory McpProviderDetailResponse.fromJson(Map<String, dynamic> json) =>
      McpProviderDetailResponse(
        provider: McpProviderItem.fromJson(_jsonMap(json['provider'])),
      );

  final McpProviderItem provider;
}

class McpMarketplaceTemplate {
  const McpMarketplaceTemplate({
    required this.key,
    required this.name,
    required this.description,
    required this.transport,
    required this.command,
    this.args = const [],
    this.env = const {},
    required this.url,
    this.headers = const {},
    required this.homepage,
    required this.sourceUrl,
  });

  factory McpMarketplaceTemplate.fromJson(Map<String, dynamic> json) =>
      McpMarketplaceTemplate(
        key: _string(json['key']),
        name: _string(json['name']),
        description: _string(json['description']),
        transport: _string(json['transport']),
        command: _string(json['command']),
        args: _stringList(json['args']),
        env: _stringMap(json['env']),
        url: _string(json['url']),
        headers: _stringMap(json['headers']),
        homepage: _string(json['homepage']),
        sourceUrl: _string(json['sourceUrl']),
      );

  Map<String, Object?> toJson() => {
        if (key.trim().isNotEmpty) 'key': key.trim(),
        if (name.trim().isNotEmpty) 'name': name.trim(),
        if (description.trim().isNotEmpty) 'description': description.trim(),
        if (transport.trim().isNotEmpty) 'transport': transport.trim(),
        if (command.trim().isNotEmpty) 'command': command.trim(),
        if (args.isNotEmpty) 'args': args,
        if (env.isNotEmpty) 'env': env,
        if (url.trim().isNotEmpty) 'url': url.trim(),
        if (headers.isNotEmpty) 'headers': headers,
        if (homepage.trim().isNotEmpty) 'homepage': homepage.trim(),
        if (sourceUrl.trim().isNotEmpty) 'sourceUrl': sourceUrl.trim(),
      };

  final String key;
  final String name;
  final String description;
  final String transport;
  final String command;
  final List<String> args;
  final Map<String, String> env;
  final String url;
  final Map<String, String> headers;
  final String homepage;
  final String sourceUrl;
}

class McpMarketplaceCatalog {
  const McpMarketplaceCatalog({
    required this.templates,
    required this.sourceUrl,
    required this.fetchedAt,
    required this.cached,
  });

  factory McpMarketplaceCatalog.fromJson(Map<String, dynamic> json) =>
      McpMarketplaceCatalog(
        templates: _list(json['templates'])
            .map((item) => McpMarketplaceTemplate.fromJson(_jsonMap(item)))
            .toList(),
        sourceUrl: _string(json['sourceUrl']),
        fetchedAt: _string(json['fetchedAt']),
        cached: _bool(json['cached']),
      );

  final List<McpMarketplaceTemplate> templates;
  final String sourceUrl;
  final String fetchedAt;
  final bool cached;
}

class McpMarketplaceParameter {
  const McpMarketplaceParameter({
    required this.name,
    required this.type,
    required this.description,
    required this.secret,
    required this.defaultEnv,
  });

  factory McpMarketplaceParameter.fromJson(Map<String, dynamic> json) =>
      McpMarketplaceParameter(
        name: _string(json['name']),
        type: _string(json['type'], fallback: 'string'),
        description: _string(json['description']),
        secret: _bool(json['secret']),
        defaultEnv: _string(json['defaultEnv']),
      );

  final String name;
  final String type;
  final String description;
  final bool secret;
  final String defaultEnv;
}

class McpProviderInstallTemplateRequest {
  const McpProviderInstallTemplateRequest({
    required this.template,
    this.values = const {},
    this.secretEnv = const {},
    this.enabled,
    this.previewOnly = false,
  });

  Map<String, Object?> toJson() => {
        'template': template.toJson(),
        if (values.isNotEmpty) 'values': values,
        if (secretEnv.isNotEmpty) 'secretEnv': secretEnv,
        if (enabled != null) 'enabled': enabled,
        if (previewOnly) 'previewOnly': true,
      };

  final McpMarketplaceTemplate template;
  final Map<String, String> values;
  final Map<String, String> secretEnv;
  final bool? enabled;
  final bool previewOnly;
}

class McpProviderInstallTemplateResponse {
  const McpProviderInstallTemplateResponse({
    required this.providerId,
    required this.serverKey,
    required this.displayName,
    required this.configPreview,
    required this.parameters,
    required this.missing,
    required this.providers,
  });

  factory McpProviderInstallTemplateResponse.fromJson(
    Map<String, dynamic> json,
  ) =>
      McpProviderInstallTemplateResponse(
        providerId: _string(json['providerId']),
        serverKey: _string(json['serverKey']),
        displayName: _string(json['displayName']),
        configPreview: _string(json['configPreview']),
        parameters: _list(json['parameters'])
            .map((item) => McpMarketplaceParameter.fromJson(_jsonMap(item)))
            .toList(),
        missing: _list(json['missing'])
            .map((item) => McpMarketplaceParameter.fromJson(_jsonMap(item)))
            .toList(),
        providers: McpProvidersResponse.fromJson(_jsonMap(json['providers'])),
      );

  final String providerId;
  final String serverKey;
  final String displayName;
  final String configPreview;
  final List<McpMarketplaceParameter> parameters;
  final List<McpMarketplaceParameter> missing;
  final McpProvidersResponse providers;
}

class McpProviderInstallCustomRequest {
  const McpProviderInstallCustomRequest({
    required this.serverKey,
    required this.url,
    this.displayName = '',
    this.description = '',
    this.transport = 'http',
    this.headers = const {},
    this.headersHelper = '',
    this.bearerToken = '',
    this.enabled = true,
    this.approvalPolicy = '',
  });

  Map<String, Object?> toJson() => {
        'serverKey': serverKey.trim(),
        'url': url.trim(),
        if (displayName.trim().isNotEmpty) 'displayName': displayName.trim(),
        if (description.trim().isNotEmpty) 'description': description.trim(),
        if (transport.trim().isNotEmpty) 'transport': transport.trim(),
        if (headers.isNotEmpty) 'headers': headers,
        if (headersHelper.trim().isNotEmpty)
          'headersHelper': headersHelper.trim(),
        if (bearerToken.trim().isNotEmpty) 'bearerToken': bearerToken.trim(),
        'enabled': enabled,
        if (approvalPolicy.trim().isNotEmpty)
          'approvalPolicy': approvalPolicy.trim(),
      };

  final String serverKey;
  final String displayName;
  final String description;
  final String url;
  final String transport;
  final Map<String, String> headers;
  final String headersHelper;
  final String bearerToken;
  final bool enabled;
  final String approvalPolicy;
}

class McpProviderInstallCustomResponse {
  const McpProviderInstallCustomResponse({
    required this.providerId,
    required this.serverKey,
    required this.displayName,
    required this.providers,
    required this.installed,
    required this.activationStatus,
  });

  factory McpProviderInstallCustomResponse.fromJson(
    Map<String, dynamic> json,
  ) =>
      McpProviderInstallCustomResponse(
        providerId: _string(json['providerId']),
        serverKey: _string(json['serverKey']),
        displayName: _string(json['displayName']),
        providers: McpProvidersResponse.fromJson(_jsonMap(json['providers'])),
        installed: _bool(json['installed']),
        activationStatus: _string(json['activationStatus']),
      );

  final String providerId;
  final String serverKey;
  final String displayName;
  final McpProvidersResponse providers;
  final bool installed;
  final String activationStatus;
}

class McpProviderInstallDeepLinkResponse {
  const McpProviderInstallDeepLinkResponse({
    required this.template,
    required this.configPreview,
    required this.parameters,
    required this.missing,
  });

  factory McpProviderInstallDeepLinkResponse.fromJson(
    Map<String, dynamic> json,
  ) =>
      McpProviderInstallDeepLinkResponse(
        template: McpMarketplaceTemplate.fromJson(_jsonMap(json['template'])),
        configPreview: _string(json['configPreview']),
        parameters: _list(json['parameters'])
            .map((item) => McpMarketplaceParameter.fromJson(_jsonMap(item)))
            .toList(),
        missing: _list(json['missing'])
            .map((item) => McpMarketplaceParameter.fromJson(_jsonMap(item)))
            .toList(),
      );

  final McpMarketplaceTemplate template;
  final String configPreview;
  final List<McpMarketplaceParameter> parameters;
  final List<McpMarketplaceParameter> missing;
}

class McpProviderItem {
  const McpProviderItem({
    required this.id,
    required this.displayName,
    required this.description,
    required this.origin,
    required this.configScope,
    required this.pluginId,
    required this.pluginName,
    required this.declaredName,
    required this.runtimeName,
    required this.sourceUrl,
    required this.transport,
    required this.command,
    required this.args,
    required this.url,
    required this.active,
    required this.approvalPolicy,
    required this.status,
    required this.phase,
    required this.authType,
    required this.authRequired,
    required this.configKeys,
    required this.missingSecrets,
    required this.toolCount,
    required this.tools,
    required this.declaredToolNames,
    required this.promptCount,
    required this.prompts,
    required this.resourceCount,
    required this.resources,
    required this.lastError,
    required this.lastTestResult,
  });

  factory McpProviderItem.fromJson(Map<String, dynamic> json) =>
      McpProviderItem(
        id: _string(json['id']),
        displayName: _string(json['displayName']),
        description: _string(json['description']),
        origin: _string(json['origin']),
        configScope: _string(json['configScope']),
        pluginId: _string(json['pluginId']),
        pluginName: _string(json['pluginName']),
        declaredName: _string(json['declaredName']),
        runtimeName: _string(json['runtimeName']),
        sourceUrl: _string(json['sourceUrl']),
        transport: _string(json['transport']),
        command: _string(json['command']),
        args: _stringList(json['args']),
        url: _string(json['url']),
        active: _bool(json['active']),
        approvalPolicy: _string(json['approvalPolicy'], fallback: 'never'),
        status: _string(json['status']),
        phase: _string(json['phase']),
        authType: _string(json['authType']),
        authRequired: _bool(json['authRequired']),
        configKeys: _stringList(json['configKeys']),
        missingSecrets: _list(json['missingSecrets'])
            .map((item) => McpProviderMissingSecret.fromJson(_jsonMap(item)))
            .toList(),
        toolCount: _int(json['toolCount']),
        tools: _list(json['tools'])
            .map((item) => McpProviderToolItem.fromJson(_jsonMap(item)))
            .toList(),
        declaredToolNames: _stringList(json['declaredToolNames']),
        promptCount: _int(json['promptCount']),
        prompts: _list(json['prompts'])
            .map((item) => McpProviderPromptItem.fromJson(_jsonMap(item)))
            .toList(),
        resourceCount: _int(json['resourceCount']),
        resources: _list(json['resources'])
            .map((item) => McpProviderResourceItem.fromJson(_jsonMap(item)))
            .toList(),
        lastError: _string(json['lastError']),
        lastTestResult: _string(json['lastTestResult']),
      );

  final String id;
  final String displayName;
  final String description;
  final String origin;
  final String configScope;
  final String pluginId;
  final String pluginName;
  final String declaredName;
  final String runtimeName;
  final String sourceUrl;
  final String transport;
  final String command;
  final List<String> args;
  final String url;
  final bool active;
  final String approvalPolicy;
  final String status;
  final String phase;
  final String authType;
  final bool authRequired;
  final List<String> configKeys;
  final List<McpProviderMissingSecret> missingSecrets;
  final int toolCount;
  final List<McpProviderToolItem> tools;
  final List<String> declaredToolNames;
  final int promptCount;
  final List<McpProviderPromptItem> prompts;
  final int resourceCount;
  final List<McpProviderResourceItem> resources;
  final String lastError;
  final String lastTestResult;

  bool get isPluginBacked =>
      pluginId.trim().isNotEmpty && declaredName.trim().isNotEmpty;
  bool get isReady => status == 'ready';
  bool get isDisabled => !active || status == 'disabled';
  bool get isBlocked => status == 'blocked_missing_secret';
  bool get needsSecrets => missingSecrets.isNotEmpty;
  bool get usesOAuth => authType.trim().toLowerCase() == 'oauth';

  List<String> get availableToolNames {
    final discovered = tools
        .map((tool) => tool.name)
        .where((name) => name.trim().isNotEmpty)
        .toList();
    return discovered.isNotEmpty ? discovered : declaredToolNames;
  }
}

class McpProviderMissingSecret {
  const McpProviderMissingSecret({
    required this.key,
    required this.prompt,
    required this.scope,
  });

  factory McpProviderMissingSecret.fromJson(Map<String, dynamic> json) =>
      McpProviderMissingSecret(
        key: _string(json['key']),
        prompt: _string(json['prompt']),
        scope: _string(json['scope'], fallback: 'user'),
      );

  final String key;
  final String prompt;
  final String scope;
}

class McpProviderToolItem {
  const McpProviderToolItem({
    required this.name,
    required this.description,
    required this.serverName,
  });

  factory McpProviderToolItem.fromJson(Map<String, dynamic> json) =>
      McpProviderToolItem(
        name: _string(json['name']),
        description: _string(json['description']),
        serverName: _string(json['serverName']),
      );

  final String name;
  final String description;
  final String serverName;
}

class McpProviderPromptItem {
  const McpProviderPromptItem({
    required this.name,
    required this.description,
    required this.arguments,
    required this.serverName,
  });

  factory McpProviderPromptItem.fromJson(Map<String, dynamic> json) =>
      McpProviderPromptItem(
        name: _string(json['name']),
        description: _string(json['description']),
        arguments: _list(json['arguments'])
            .map((item) =>
                McpProviderPromptArgumentItem.fromJson(_jsonMap(item)))
            .toList(),
        serverName: _string(json['serverName']),
      );

  final String name;
  final String description;
  final List<McpProviderPromptArgumentItem> arguments;
  final String serverName;
}

class McpProviderPromptArgumentItem {
  const McpProviderPromptArgumentItem({
    required this.name,
    required this.description,
    required this.required,
  });

  factory McpProviderPromptArgumentItem.fromJson(Map<String, dynamic> json) =>
      McpProviderPromptArgumentItem(
        name: _string(json['name']),
        description: _string(json['description']),
        required: _bool(json['required']),
      );

  final String name;
  final String description;
  final bool required;
}

class McpProviderResourceItem {
  const McpProviderResourceItem({
    required this.uri,
    required this.name,
    required this.description,
    required this.mimeType,
    required this.serverName,
  });

  factory McpProviderResourceItem.fromJson(Map<String, dynamic> json) =>
      McpProviderResourceItem(
        uri: _string(json['uri']),
        name: _string(json['name']),
        description: _string(json['description']),
        mimeType: _string(json['mimeType']),
        serverName: _string(json['serverName']),
      );

  final String uri;
  final String name;
  final String description;
  final String mimeType;
  final String serverName;
}

class McpProviderFailure {
  const McpProviderFailure({
    required this.pluginRoot,
    required this.kind,
    required this.source,
    required this.error,
  });

  factory McpProviderFailure.fromJson(Map<String, dynamic> json) =>
      McpProviderFailure(
        pluginRoot: _string(json['pluginRoot']),
        kind: _string(json['kind']),
        source: _string(json['source']),
        error: _string(json['error']),
      );

  final String pluginRoot;
  final String kind;
  final String source;
  final String error;
}

class PluginSummaryItem {
  PluginSummaryItem({
    required this.id,
    required this.name,
    required this.version,
    required this.description,
    required this.kind,
    required this.enabled,
    required this.state,
    required this.lastError,
    required this.toolCount,
    required this.root,
    required this.ui,
    required this.mcp,
    required this.mcpClient,
  });

  factory PluginSummaryItem.fromJson(Map<String, dynamic> json) {
    return PluginSummaryItem(
      id: _string(json['id']),
      name: _string(json['name'], fallback: _string(json['id'])),
      version: _string(json['version']),
      description: _string(json['description']),
      kind: _string(json['kind']),
      enabled: _bool(json['enabled']),
      state: _string(json['state']),
      lastError: _string(json['lastError']),
      toolCount: _int(json['toolCount']),
      root: _string(json['root']),
      ui: PluginUIManifestItem.fromJson(_jsonMap(json['ui'])),
      mcp: PluginMcpSummary.fromJson(_jsonMap(json['mcp'])),
      mcpClient: PluginMcpClientSummary.fromJson(_jsonMap(json['mcpClient'])),
    );
  }

  final String id;
  final String name;
  final String version;
  final String description;
  final String kind;
  final bool enabled;
  final String state;
  final String lastError;
  final int toolCount;
  final String root;
  final PluginUIManifestItem ui;
  final PluginMcpSummary mcp;
  final PluginMcpClientSummary mcpClient;

  bool get hasRightSidebarTabs => ui.rightSidebarTabs.isNotEmpty;
}

class PluginMcpClientSummary {
  const PluginMcpClientSummary({
    required this.clientKind,
    required this.sourceUrl,
    required this.intent,
    required this.serverKey,
    required this.transportSummary,
    required this.authStatus,
    required this.status,
    required this.lastTestResult,
    required this.discoveredToolCount,
    required this.discoveredResourceCount,
  });

  factory PluginMcpClientSummary.fromJson(Map<String, dynamic> json) =>
      PluginMcpClientSummary(
        clientKind: _string(json['clientKind']),
        sourceUrl: _string(json['sourceUrl']),
        intent: _string(json['intent']),
        serverKey: _string(json['serverKey']),
        transportSummary: _string(json['transportSummary']),
        authStatus: _string(json['authStatus']),
        status: _string(json['status']),
        lastTestResult: _string(json['lastTestResult']),
        discoveredToolCount: _int(json['discoveredToolCount']),
        discoveredResourceCount: _int(json['discoveredResourceCount']),
      );

  static const empty = PluginMcpClientSummary(
    clientKind: '',
    sourceUrl: '',
    intent: '',
    serverKey: '',
    transportSummary: '',
    authStatus: '',
    status: '',
    lastTestResult: '',
    discoveredToolCount: 0,
    discoveredResourceCount: 0,
  );

  final String clientKind;
  final String sourceUrl;
  final String intent;
  final String serverKey;
  final String transportSummary;
  final String authStatus;
  final String status;
  final String lastTestResult;
  final int discoveredToolCount;
  final int discoveredResourceCount;

  bool get isMcpConnectClient => clientKind == 'mcp-connect';

  bool get canConnect {
    final normalized = status.trim().toLowerCase();
    return isMcpConnectClient &&
        (normalized.isEmpty ||
            normalized == 'not connected' ||
            normalized == 'failed' ||
            normalized == 'needs auth' ||
            normalized == 'missing credentials');
  }
}

class PluginMcpSummary {
  const PluginMcpSummary({
    required this.declaredCount,
    required this.readyCount,
    required this.blockedCount,
    required this.failedCount,
    required this.toolCount,
    required this.toolNames,
    required this.tools,
    required this.servers,
  });

  factory PluginMcpSummary.fromJson(Map<String, dynamic> json) {
    final parsedTools = _list(json['tools'])
        .map((item) => PluginMcpToolItem.fromJson(_jsonMap(item)))
        .where((tool) => tool.name.isNotEmpty)
        .toList();
    final toolNames = _stringList(json['toolNames']);
    final tools = parsedTools.isNotEmpty
        ? parsedTools
        : toolNames
            .map((name) => PluginMcpToolItem(
                  name: name,
                  serverName: '',
                  description: '',
                ))
            .toList();
    return PluginMcpSummary(
      declaredCount: _int(json['declaredCount']),
      readyCount: _int(json['readyCount']),
      blockedCount: _int(json['blockedCount']),
      failedCount: _int(json['failedCount']),
      toolCount: _int(json['toolCount']),
      toolNames: toolNames.isNotEmpty
          ? toolNames
          : tools.map((tool) => tool.name).toList(),
      tools: tools,
      servers: _list(json['servers'])
          .map((item) => PluginMcpServerStatus.fromJson(_jsonMap(item)))
          .toList(),
    );
  }

  static const empty = PluginMcpSummary(
    declaredCount: 0,
    readyCount: 0,
    blockedCount: 0,
    failedCount: 0,
    toolCount: 0,
    toolNames: <String>[],
    tools: <PluginMcpToolItem>[],
    servers: <PluginMcpServerStatus>[],
  );

  final int declaredCount;
  final int readyCount;
  final int blockedCount;
  final int failedCount;
  final int toolCount;
  final List<String> toolNames;
  final List<PluginMcpToolItem> tools;
  final List<PluginMcpServerStatus> servers;

  bool get hasServers => declaredCount > 0;
  bool get needsSecrets => blockedCount > 0;
}

class PluginMcpToolItem {
  const PluginMcpToolItem({
    required this.name,
    required this.serverName,
    required this.description,
  });

  factory PluginMcpToolItem.fromJson(Map<String, dynamic> json) =>
      PluginMcpToolItem(
        name: _string(json['name']),
        serverName: _string(json['serverName']),
        description: _string(json['description']),
      );

  final String name;
  final String serverName;
  final String description;
}

class PluginMcpSmokeTestSpec {
  const PluginMcpSmokeTestSpec({
    required this.name,
    required this.tool,
  });

  Map<String, Object?> toJson() => {
        'name': name,
        'tool': tool,
        'expect': {'success': true, 'nonEmpty': true},
      };

  final String name;
  final String tool;
}

class PluginMcpGuideRequest {
  const PluginMcpGuideRequest({
    required this.source,
    required this.serverName,
    required this.bundleName,
    this.requiredSecrets = const {},
    this.smokeTests = const [],
  });

  Map<String, Object?> toJson() => {
        'source': source,
        if (serverName.trim().isNotEmpty) 'serverName': serverName.trim(),
        if (bundleName.trim().isNotEmpty) 'bundleName': bundleName.trim(),
        if (requiredSecrets.isNotEmpty) 'requiredSecrets': requiredSecrets,
        if (smokeTests.isNotEmpty)
          'smokeTests': smokeTests.map((test) => test.toJson()).toList(),
      };

  final String source;
  final String serverName;
  final String bundleName;
  final Map<String, String> requiredSecrets;
  final List<PluginMcpSmokeTestSpec> smokeTests;
}

class PluginMcpGuideResult {
  PluginMcpGuideResult({
    required this.pluginId,
    required this.manifestPath,
    required this.sourceKind,
    required this.serverName,
    required this.plugins,
  });

  factory PluginMcpGuideResult.fromJson(Map<String, dynamic> json) {
    final pluginsJson = _jsonMap(json['plugins']);
    return PluginMcpGuideResult(
      pluginId: _string(json['pluginId']),
      manifestPath: _string(json['manifestPath']),
      sourceKind: _string(json['sourceKind']),
      serverName: _string(json['serverName']),
      plugins: _list(pluginsJson['plugins'])
          .map((item) => PluginSummaryItem.fromJson(_jsonMap(item)))
          .toList(),
    );
  }

  final String pluginId;
  final String manifestPath;
  final String sourceKind;
  final String serverName;
  final List<PluginSummaryItem> plugins;
}

class PluginMcpStatus {
  PluginMcpStatus({
    required this.pluginId,
    required this.servers,
    required this.summary,
  });

  factory PluginMcpStatus.fromJson(Map<String, dynamic> json) =>
      PluginMcpStatus(
        pluginId: _string(json['pluginId']),
        servers: _list(json['servers'])
            .map((item) => PluginMcpServerStatus.fromJson(_jsonMap(item)))
            .toList(),
        summary: PluginMcpSummary.fromJson(_jsonMap(json['summary'])),
      );

  final String pluginId;
  final List<PluginMcpServerStatus> servers;
  final PluginMcpSummary summary;
}

class PluginMcpServerStatus {
  PluginMcpServerStatus({
    required this.declaredName,
    required this.runtimeName,
    required this.connectServer,
    required this.transport,
    required this.url,
    required this.authType,
    required this.authRequired,
    required this.oauthStatus,
    required this.canOAuthConnect,
    required this.state,
    required this.phase,
    required this.toolCount,
    required this.resourceCount,
    required this.missingSecrets,
    required this.smokeTests,
    required this.toolsets,
    required this.defaultToolsets,
    required this.toolsetsSource,
    required this.toolsetsHeader,
    required this.toolsHeader,
    required this.readOnlyHeader,
    required this.lockdownHeader,
    required this.insidersHeader,
    required this.error,
  });

  factory PluginMcpServerStatus.fromJson(Map<String, dynamic> json) =>
      PluginMcpServerStatus(
        declaredName: _string(json['declaredName']),
        runtimeName: _string(json['runtimeName']),
        connectServer: _string(json['connectServer']),
        transport: _string(json['transport']),
        url: _string(json['url']),
        authType: _string(json['authType']),
        authRequired: _bool(json['authRequired']),
        oauthStatus: _string(json['oauthStatus']),
        canOAuthConnect: _bool(json['canOAuthConnect']),
        state: _string(json['state']),
        phase: _string(json['phase']),
        toolCount: _int(json['toolCount']),
        resourceCount: _int(json['resourceCount']),
        missingSecrets: _list(json['missingSecrets'])
            .map((item) => PluginMcpMissingSecret.fromJson(_jsonMap(item)))
            .toList(),
        smokeTests: _list(json['smokeTests'])
            .map((item) => PluginMcpSmokeStatus.fromJson(_jsonMap(item)))
            .toList(),
        toolsets: _list(json['toolsets'])
            .map((item) => PluginMcpToolsetItem.fromJson(_jsonMap(item)))
            .toList(),
        defaultToolsets: _stringList(json['defaultToolsets']),
        toolsetsSource: _string(json['toolsetsSource']),
        toolsetsHeader: _string(json['toolsetsHeader']),
        toolsHeader: _string(json['toolsHeader']),
        readOnlyHeader: _string(json['readOnlyHeader']),
        lockdownHeader: _string(json['lockdownHeader']),
        insidersHeader: _string(json['insidersHeader']),
        error: _string(json['error']),
      );

  final String declaredName;
  final String runtimeName;
  final String connectServer;
  final String transport;
  final String url;
  final String authType;
  final bool authRequired;
  final String oauthStatus;
  final bool canOAuthConnect;
  final String state;
  final String phase;
  final int toolCount;
  final int resourceCount;
  final List<PluginMcpMissingSecret> missingSecrets;
  final List<PluginMcpSmokeStatus> smokeTests;
  final List<PluginMcpToolsetItem> toolsets;
  final List<String> defaultToolsets;
  final String toolsetsSource;
  final String toolsetsHeader;
  final String toolsHeader;
  final String readOnlyHeader;
  final String lockdownHeader;
  final String insidersHeader;
  final String error;

  bool get isReady => state == 'ready';
  bool get isBlocked => state == 'blocked_missing_secret';
  bool get usesOAuth => authType.trim().toLowerCase() == 'oauth';
}

class PluginMcpToolsetItem {
  const PluginMcpToolsetItem({
    required this.name,
    required this.description,
    required this.availability,
    required this.url,
    required this.readOnlyUrl,
    required this.isDefault,
    required this.special,
  });

  factory PluginMcpToolsetItem.fromJson(Map<String, dynamic> json) =>
      PluginMcpToolsetItem(
        name: _string(json['name']),
        description: _string(json['description']),
        availability: _string(json['availability']),
        url: _string(json['url']),
        readOnlyUrl: _string(json['readOnlyUrl']),
        isDefault: _bool(json['default']),
        special: _bool(json['special']),
      );

  final String name;
  final String description;
  final String availability;
  final String url;
  final String readOnlyUrl;
  final bool isDefault;
  final bool special;
}

class PluginMcpOAuthBeginResult {
  PluginMcpOAuthBeginResult({
    required this.pluginId,
    required this.serverName,
    required this.connectServer,
    required this.status,
    required this.authorizationUrl,
    required this.redirectUri,
    required this.message,
    required this.opened,
    required this.auth,
  });

  factory PluginMcpOAuthBeginResult.fromJson(Map<String, dynamic> json) =>
      PluginMcpOAuthBeginResult(
        pluginId: _string(json['pluginId']),
        serverName:
            _string(json['serverName'], fallback: _string(json['server'])),
        connectServer: _string(json['connectServer']),
        status: _string(json['status']),
        authorizationUrl: _string(json['authorizationUrl']),
        redirectUri: _string(json['redirectUri']),
        message: _string(json['message']),
        opened: _bool(json['opened']),
        auth: Map<String, dynamic>.from(_jsonMap(json['auth'])),
      );

  final String pluginId;
  final String serverName;
  final String connectServer;
  final String status;
  final String authorizationUrl;
  final String redirectUri;
  final String message;
  final bool opened;
  final Map<String, dynamic> auth;
}

class PluginMcpMissingSecret {
  PluginMcpMissingSecret({
    required this.key,
    required this.prompt,
    required this.scope,
  });

  factory PluginMcpMissingSecret.fromJson(Map<String, dynamic> json) =>
      PluginMcpMissingSecret(
        key: _string(json['key']),
        prompt: _string(json['prompt']),
        scope: _string(json['scope'], fallback: 'user'),
      );

  final String key;
  final String prompt;
  final String scope;
}

class PluginMcpSmokeStatus {
  PluginMcpSmokeStatus({
    required this.name,
    required this.tool,
    required this.state,
    required this.error,
  });

  factory PluginMcpSmokeStatus.fromJson(Map<String, dynamic> json) =>
      PluginMcpSmokeStatus(
        name: _string(json['name']),
        tool: _string(json['tool']),
        state: _string(json['state']),
        error: _string(json['error']),
      );

  final String name;
  final String tool;
  final String state;
  final String error;
}

class PluginUIManifestItem {
  const PluginUIManifestItem({
    required this.icon,
    required this.rightSidebarTabs,
  });

  factory PluginUIManifestItem.fromJson(Map<String, dynamic> json) {
    return PluginUIManifestItem(
      icon: _string(json['icon'], fallback: 'extension'),
      rightSidebarTabs: _list(json['rightSidebarTabs'])
          .map((item) => PluginRightSidebarTabItem.fromJson(_jsonMap(item)))
          .where((tab) => tab.id.isNotEmpty && tab.title.isNotEmpty)
          .toList(),
    );
  }

  static const empty = PluginUIManifestItem(
    icon: 'extension',
    rightSidebarTabs: [],
  );

  final String icon;
  final List<PluginRightSidebarTabItem> rightSidebarTabs;
}

class PluginRightSidebarTabItem {
  const PluginRightSidebarTabItem({
    required this.id,
    required this.title,
    required this.icon,
    required this.description,
    required this.renderer,
    required this.tool,
    required this.inputLabel,
    required this.inputHint,
    required this.defaultOpen,
    required this.actions,
  });

  factory PluginRightSidebarTabItem.fromJson(Map<String, dynamic> json) {
    final title = _string(json['title'], fallback: _string(json['id']));
    return PluginRightSidebarTabItem(
      id: _string(json['id']),
      title: title,
      icon: _string(json['icon'], fallback: 'extension'),
      description: _string(json['description']),
      renderer: _string(json['renderer'], fallback: 'workflowPanel'),
      tool: _string(json['tool']),
      inputLabel: _string(json['inputLabel'], fallback: 'Request'),
      inputHint: _string(json['inputHint']),
      defaultOpen: _bool(json['defaultOpen']),
      actions: _list(json['actions'])
          .map((item) => PluginRightSidebarActionItem.fromJson(_jsonMap(item)))
          .where((action) => action.label.isNotEmpty)
          .toList(),
    );
  }

  final String id;
  final String title;
  final String icon;
  final String description;
  final String renderer;
  final String tool;
  final String inputLabel;
  final String inputHint;
  final bool defaultOpen;
  final List<PluginRightSidebarActionItem> actions;
}

const pluginActionExecutionAssistantWorkflow = 'assistant_workflow';
const pluginActionExecutionDirect = 'direct';

class PluginRightSidebarActionItem {
  const PluginRightSidebarActionItem({
    required this.id,
    required this.label,
    required this.description,
    required this.tool,
    required this.action,
    required this.promptTemplate,
    required this.execution,
    required this.primary,
  });

  factory PluginRightSidebarActionItem.fromJson(Map<String, dynamic> json) {
    final action = _string(json['action']);
    return PluginRightSidebarActionItem(
      id: _string(json['id'], fallback: action),
      label: _string(json['label']),
      description: _string(json['description']),
      tool: _string(json['tool']),
      action: action,
      promptTemplate: _string(json['promptTemplate']),
      execution: _string(json['execution']),
      primary: _bool(json['primary']),
    );
  }

  final String id;
  final String label;
  final String description;
  final String tool;
  final String action;
  final String promptTemplate;
  final String execution;
  final bool primary;

  bool get isAssistantWorkflow =>
      execution.trim() == pluginActionExecutionAssistantWorkflow;

  bool get isDirectExecution => execution.trim() == pluginActionExecutionDirect;
}

String pluginRightSidebarActionExecution(
  PluginRightSidebarTabItem tab,
  PluginRightSidebarActionItem action,
) {
  final execution = action.execution.trim();
  if (execution == pluginActionExecutionDirect ||
      execution == pluginActionExecutionAssistantWorkflow) {
    return execution;
  }
  if (tab.renderer.trim() == 'workflowPanel') {
    return pluginActionExecutionAssistantWorkflow;
  }
  return pluginActionExecutionDirect;
}

String pluginRightSidebarTabKey(
  PluginSummaryItem plugin,
  PluginRightSidebarTabItem tab,
) {
  return '${plugin.id}:${tab.id}';
}

String pluginSidebarActionDisplayText({
  required PluginSummaryItem plugin,
  required PluginRightSidebarActionItem action,
}) {
  final pluginName =
      plugin.name.trim().isEmpty ? plugin.id.trim() : plugin.name.trim();
  final actionLabel = action.label.trim();
  if (actionLabel.isEmpty) {
    return '$pluginName action';
  }
  return '$pluginName: $actionLabel';
}

String pluginSidebarDirectActionPrompt({
  required PluginSummaryItem plugin,
  required PluginRightSidebarTabItem tab,
  required PluginRightSidebarActionItem action,
  required String input,
}) {
  final trimmedInput = input.trim();
  final tool = (action.tool.trim().isNotEmpty ? action.tool : tab.tool).trim();
  final actionName = action.action.trim();
  final template = action.promptTemplate.trim();
  if (template.isNotEmpty) {
    return template
        .replaceAll('{plugin}', plugin.name)
        .replaceAll('{tool}', tool)
        .replaceAll('{action}', actionName)
        .replaceAll('{input}', trimmedInput);
  }
  final payload = <String, Object>{};
  if (actionName.isNotEmpty) {
    payload['action'] = actionName;
  }
  if (trimmedInput.isNotEmpty) {
    payload['args'] = trimmedInput;
    payload['objective'] = trimmedInput;
  }
  final encoded = jsonEncode(payload);
  return '/plugin run ${tool.isEmpty ? plugin.name : tool} $encoded';
}

String pluginSidebarActionPrompt({
  required PluginSummaryItem plugin,
  required PluginRightSidebarTabItem tab,
  required PluginRightSidebarActionItem action,
  required String input,
}) {
  return pluginSidebarDirectActionPrompt(
    plugin: plugin,
    tab: tab,
    action: action,
    input: input,
  );
}

String pluginSidebarAssistantWorkflowPrompt({
  required PluginSummaryItem plugin,
  required PluginRightSidebarTabItem tab,
  required PluginRightSidebarActionItem action,
  required String input,
}) {
  final pluginName =
      plugin.name.trim().isEmpty ? plugin.id.trim() : plugin.name.trim();
  final actionLabel =
      action.label.trim().isEmpty ? action.action.trim() : action.label.trim();
  final actionName = action.action.trim();
  final tool = (action.tool.trim().isNotEmpty ? action.tool : tab.tool).trim();
  final trimmedInput = input.trim();
  final buffer = StringBuffer()
    ..writeln('Run the $pluginName right-panel workflow "$actionLabel".')
    ..writeln()
    ..writeln('Workflow metadata:')
    ..writeln('- Plugin: $pluginName')
    ..writeln('- Tool: ${tool.isEmpty ? plugin.id : tool}')
    ..writeln('- Action: ${actionName.isEmpty ? action.id : actionName}')
    ..writeln('- Source: right panel')
    ..writeln();
  if (trimmedInput.isNotEmpty) {
    buffer
      ..writeln('User-provided context:')
      ..writeln(trimmedInput)
      ..writeln();
  } else {
    buffer
      ..writeln('User-provided context: none')
      ..writeln();
  }
  final hasMcpServers = plugin.mcp.hasServers;
  buffer
    ..writeln('Instructions:')
    ..writeln(
      '1. Use the ${tool.isEmpty ? pluginName : tool} plugin tool with action `${actionName.isEmpty ? action.id : actionName}` when the workflow needs plugin execution.',
    );
  if (hasMcpServers) {
    buffer
      ..writeln(
        '2. Use the configured MCP server only when the workflow needs live external state.',
      )
      ..writeln(
        '3. Discover available MCP tools before attempting live $pluginName operations.',
      )
      ..writeln(
        '4. Ask only for missing blockers, such as required context, credentials, dependencies, or approval for mutations.',
      )
      ..writeln(
        '5. Do not perform destructive, publishing, deployment, or external-state-changing operations unless the user explicitly approves that mutation in this conversation.',
      )
      ..writeln(
        '6. If the $pluginName plugin or MCP server is unavailable, explain the recovery steps clearly and avoid exposing raw plugin workflow JSON.',
      )
      ..writeln(
        '7. Present the result as a concise assistant response for the user, not as a plugin tool transcript.',
      );
  } else {
    buffer
      ..writeln(
        '2. Ask only for missing blockers, such as required context, credentials, dependencies, or approval for mutations.',
      )
      ..writeln(
        '3. Do not perform destructive, publishing, deployment, or external-state-changing operations unless the user explicitly approves that mutation in this conversation.',
      )
      ..writeln(
        '4. If the $pluginName plugin is unavailable, explain the recovery steps clearly and avoid exposing raw plugin workflow JSON.',
      )
      ..writeln(
        '5. Present the result as a concise assistant response for the user, not as a plugin tool transcript.',
      );
  }
  return buffer.toString().trimRight();
}

class RuntimeDiff {
  RuntimeDiff({
    required this.diff,
    required this.hasChanges,
    required this.truncated,
    required this.error,
    this.baseRef = '',
    this.headRef = '',
    this.defaultBranch = '',
    this.warning = '',
  });

  factory RuntimeDiff.fromJson(Map<String, dynamic> json) {
    return RuntimeDiff(
      diff: _string(json['diff']),
      hasChanges: _bool(json['hasChanges']),
      truncated: _bool(json['truncated']),
      error: _string(json['error']),
      baseRef: _string(json['baseRef'], fallback: _string(json['base_ref'])),
      headRef: _string(json['headRef'], fallback: _string(json['head_ref'])),
      defaultBranch: _string(
        json['defaultBranch'],
        fallback: _string(json['default_branch']),
      ),
      warning: _string(json['warning']),
    );
  }

  final String diff;
  final bool hasChanges;
  final bool truncated;
  final String error;
  final String baseRef;
  final String headRef;
  final String defaultBranch;
  final String warning;
}

enum RuntimeGitAction {
  commit,
  push,
  mergeDefault,
  createTag,
}

extension RuntimeGitActionApi on RuntimeGitAction {
  String get apiValue {
    switch (this) {
      case RuntimeGitAction.commit:
        return 'commit';
      case RuntimeGitAction.push:
        return 'push';
      case RuntimeGitAction.mergeDefault:
        return 'merge_default';
      case RuntimeGitAction.createTag:
        return 'create_tag';
    }
  }

  String get label {
    switch (this) {
      case RuntimeGitAction.commit:
        return 'Auto generate commit';
      case RuntimeGitAction.push:
        return 'Push code to cloud';
      case RuntimeGitAction.mergeDefault:
        return 'Merge default branch';
      case RuntimeGitAction.createTag:
        return 'Create new tag';
    }
  }

  String get doneLabel {
    switch (this) {
      case RuntimeGitAction.commit:
        return 'Commit created';
      case RuntimeGitAction.push:
        return 'Code pushed';
      case RuntimeGitAction.mergeDefault:
        return 'Default branch merged';
      case RuntimeGitAction.createTag:
        return 'Tag created';
    }
  }
}

String runtimeGitActionLabel(RuntimeGitAction action) => action.label;

String runtimeGitActionDoneLabel(RuntimeGitAction action) => action.doneLabel;

class RuntimeGitActionResult {
  RuntimeGitActionResult({
    required this.action,
    required this.message,
    required this.output,
    required this.status,
  });

  factory RuntimeGitActionResult.fromJson(Map<String, dynamic> json) {
    return RuntimeGitActionResult(
      action: _string(json['action']),
      message: _string(json['message']),
      output: _string(json['output']),
      status: RuntimeGitStatus.fromJson(_jsonMap(json['status'])),
    );
  }

  final String action;
  final String message;
  final String output;
  final RuntimeGitStatus status;
}

class RuntimeGitStatus {
  RuntimeGitStatus({
    required this.root,
    required this.currentBranch,
    required this.head,
    required this.upstream,
    required this.ahead,
    required this.behind,
    required this.dirty,
    required this.changedFiles,
    required this.added,
    required this.removed,
    required this.branches,
    required this.reviewComments,
    required this.error,
  });

  factory RuntimeGitStatus.fromJson(Map<String, dynamic> json) {
    return RuntimeGitStatus(
      root: _string(json['root']),
      currentBranch: _string(json['currentBranch']),
      head: _string(json['head']),
      upstream: _string(json['upstream']),
      ahead: _int(json['ahead']),
      behind: _int(json['behind']),
      dirty: _bool(json['dirty']),
      changedFiles: _int(json['changedFiles']),
      added: _int(json['added']),
      removed: _int(json['removed']),
      branches: _list(json['branches'])
          .map((item) => RuntimeGitBranch.fromJson(_jsonMap(item)))
          .toList(),
      reviewComments: _list(json['reviewComments'])
          .map((item) => GitReviewComment.fromJson(_jsonMap(item)))
          .toList(),
      error: _string(json['error']),
    );
  }

  factory RuntimeGitStatus.empty({String error = ''}) {
    return RuntimeGitStatus(
      root: '',
      currentBranch: '',
      head: '',
      upstream: '',
      ahead: 0,
      behind: 0,
      dirty: false,
      changedFiles: 0,
      added: 0,
      removed: 0,
      branches: const [],
      reviewComments: const [],
      error: error,
    );
  }

  final String root;
  final String currentBranch;
  final String head;
  final String upstream;
  final int ahead;
  final int behind;
  final bool dirty;
  final int changedFiles;
  final int added;
  final int removed;
  final List<RuntimeGitBranch> branches;
  final List<GitReviewComment> reviewComments;
  final String error;

  RuntimeGitStatus copyWith({
    List<GitReviewComment>? reviewComments,
    String? error,
  }) {
    return RuntimeGitStatus(
      root: root,
      currentBranch: currentBranch,
      head: head,
      upstream: upstream,
      ahead: ahead,
      behind: behind,
      dirty: dirty,
      changedFiles: changedFiles,
      added: added,
      removed: removed,
      branches: branches,
      reviewComments: reviewComments ?? this.reviewComments,
      error: error ?? this.error,
    );
  }
}

class RuntimeGitBranch {
  RuntimeGitBranch({
    required this.name,
    required this.current,
    required this.remote,
    required this.upstream,
    required this.commit,
    required this.subject,
    required this.ahead,
    required this.behind,
    required this.lastCommit,
  });

  factory RuntimeGitBranch.fromJson(Map<String, dynamic> json) {
    return RuntimeGitBranch(
      name: _string(json['name']),
      current: _bool(json['current']),
      remote: _bool(json['remote']),
      upstream: _string(json['upstream']),
      commit: _string(json['commit']),
      subject: _string(json['subject']),
      ahead: _int(json['ahead']),
      behind: _int(json['behind']),
      lastCommit: _string(json['lastCommit']),
    );
  }

  final String name;
  final bool current;
  final bool remote;
  final String upstream;
  final String commit;
  final String subject;
  final int ahead;
  final int behind;
  final String lastCommit;
}

class GitReviewComment {
  GitReviewComment({
    required this.id,
    required this.file,
    required this.line,
    required this.body,
    required this.author,
    required this.state,
    required this.createdAt,
  });

  factory GitReviewComment.fromJson(Map<String, dynamic> json) {
    return GitReviewComment(
      id: _string(json['id']),
      file: _string(json['file']),
      line: _int(json['line']),
      body: _string(json['body']),
      author: _string(json['author']),
      state: _string(json['state']),
      createdAt: _string(json['createdAt']),
    );
  }

  final String id;
  final String file;
  final int line;
  final String body;
  final String author;
  final String state;
  final String createdAt;
}

class GitReviewCommentDraft {
  GitReviewCommentDraft({
    required this.file,
    required this.line,
    required this.body,
  });

  final String file;
  final int line;
  final String body;

  Map<String, Object?> toJson() {
    return {
      'file': file.trim(),
      'line': line,
      'body': body.trim(),
    };
  }
}

Future<RuntimeGitStatus> loadLocalGitStatus(String cwd) async {
  return loadGitStatusWithRunner(
    cwd,
    runGit: runLocalGit,
    readComments: readLocalGitReviewComments,
  );
}

Future<RuntimeGitStatus> loadGitStatusWithRunner(
  String cwd, {
  required Future<String> Function(String cwd, List<String> args) runGit,
  required Future<List<GitReviewComment>> Function(String cwd) readComments,
}) async {
  final workspace = cwd.trim();
  if (workspace.isEmpty) {
    return RuntimeGitStatus.empty(error: 'Git workspace path is empty.');
  }
  String root;
  try {
    root = (await runGit(workspace, ['rev-parse', '--show-toplevel'])).trim();
  } catch (error) {
    return RuntimeGitStatus.empty(error: 'Git workspace unavailable: $error');
  }
  Future<String> optional(List<String> args) async {
    try {
      return await runGit(root, args);
    } catch (_) {
      return '';
    }
  }

  final currentBranch = (await optional(['branch', '--show-current'])).trim();
  final head = (await optional(['rev-parse', '--short', 'HEAD'])).trim();
  final upstream = (await optional([
    'rev-parse',
    '--abbrev-ref',
    '--symbolic-full-name',
    '@{upstream}',
  ]))
      .trim();
  final sync = await loadGitAheadBehind(root, upstream, runGit: runGit);
  final branches = await loadGitBranches(root, currentBranch, runGit: runGit);
  final stats = await _loadGitStats(root, runGit: runGit);
  final comments = await readComments(root);
  return RuntimeGitStatus(
    root: root,
    currentBranch: currentBranch,
    head: head,
    upstream: upstream,
    ahead: sync.ahead,
    behind: sync.behind,
    dirty: stats.dirty,
    changedFiles: stats.changedFiles,
    added: stats.added,
    removed: stats.removed,
    branches: branches,
    reviewComments: comments,
    error: '',
  );
}

Future<String> runLocalGit(String cwd, List<String> args) async {
  final result = await io.Process.run(
    'git',
    args,
    workingDirectory: cwd.trim().isEmpty ? null : cwd.trim(),
  );
  final stdout = result.stdout?.toString() ?? '';
  final stderr = result.stderr?.toString() ?? '';
  if (result.exitCode != 0) {
    final message = stderr.trim().isNotEmpty ? stderr.trim() : stdout.trim();
    throw Exception(message.isEmpty
        ? 'git ${args.join(' ')} failed with exit ${result.exitCode}'
        : message);
  }
  return stdout;
}

Future<String> runLocalGitOptional(String cwd, List<String> args) async {
  return gitOptionalWithRunner(cwd, args, runGit: runLocalGit);
}

Future<String> gitOptionalWithRunner(
  String cwd,
  List<String> args, {
  required GitRunner runGit,
}) async {
  try {
    return await runGit(cwd, args);
  } catch (_) {
    return '';
  }
}

typedef GitRunner = Future<String> Function(String cwd, List<String> args);

Future<void> checkoutGitBranchWithRunner(
  String cwd,
  String branch, {
  required GitRunner runGit,
}) async {
  final target = branch.trim();
  if (isUnsafeGitBranchSelection(target)) {
    throw Exception('invalid branch name');
  }
  if (await gitRefExistsWithRunner(cwd, 'refs/heads/$target', runGit: runGit)) {
    await runGit(cwd, ['switch', target]);
    return;
  }
  if (await gitRefExistsWithRunner(
    cwd,
    'refs/remotes/$target',
    runGit: runGit,
  )) {
    final local = remoteTrackingLocalName(target);
    if (local.isEmpty) {
      throw Exception('cannot derive local branch name for $target');
    }
    if (await gitRefExistsWithRunner(
      cwd,
      'refs/heads/$local',
      runGit: runGit,
    )) {
      await runGit(cwd, ['switch', local]);
      return;
    }
    await runGit(cwd, ['switch', '--track', target]);
    return;
  }
  await runGit(cwd, ['switch', target]);
}

Future<bool> gitRefExistsWithRunner(
  String cwd,
  String ref, {
  required GitRunner runGit,
}) async {
  try {
    await runGit(cwd, ['show-ref', '--verify', '--quiet', ref]);
    return true;
  } catch (_) {
    return false;
  }
}

Future<String> generateGitCommitMessageWithRunner(
  String cwd, {
  required GitRunner runGit,
}) async {
  var out = (await gitOptionalWithRunner(
    cwd,
    ['diff', '--cached', '--name-only'],
    runGit: runGit,
  ))
      .trim();
  if (out.isEmpty) {
    out = (await gitOptionalWithRunner(
      cwd,
      ['diff', '--name-only'],
      runGit: runGit,
    ))
        .trim();
  }
  if (out.isEmpty) {
    out = (await gitOptionalWithRunner(
      cwd,
      ['status', '--porcelain=v1'],
      runGit: runGit,
    ))
        .trim();
  }
  final files = out
      .split(RegExp(r'\s+'))
      .map((item) => item.trim())
      .where((item) => item.isNotEmpty)
      .toList();
  if (files.isEmpty) {
    return 'chore: update workspace';
  }
  final area = gitCommitAreaFromPath(files.first);
  if (files.length == 1) {
    return 'chore: update $area';
  }
  return 'chore: update $area and related files';
}

String gitCommitAreaFromPath(String path) {
  final trimmed =
      path.trim().replaceAll('\\', '/').replaceAll(RegExp(r'^/+|/+$'), '');
  if (trimmed.isEmpty) {
    return 'workspace';
  }
  final parts = trimmed.split('/').where((part) => part.isNotEmpty).toList();
  if (parts.length >= 2) {
    return '${parts[0]}/${parts[1]}';
  }
  return parts.first;
}

Future<String> defaultGitMergeTargetWithRunner(
  String cwd, {
  required GitRunner runGit,
}) async {
  for (final ref in const ['origin/HEAD', 'refs/remotes/origin/HEAD']) {
    final out = (await gitOptionalWithRunner(
      cwd,
      ['symbolic-ref', '--short', ref],
      runGit: runGit,
    ))
        .trim();
    if (out.isNotEmpty && !out.endsWith('/HEAD')) {
      return out;
    }
  }
  for (final candidate in const [
    'origin/main',
    'origin/master',
    'main',
    'master'
  ]) {
    if (await gitRefExistsWithRunner(
          cwd,
          'refs/remotes/$candidate',
          runGit: runGit,
        ) ||
        await gitRefExistsWithRunner(
          cwd,
          'refs/heads/$candidate',
          runGit: runGit,
        )) {
      return candidate;
    }
  }
  return '';
}

String defaultGitTagName() {
  final now = DateTime.now();
  String two(int value) => value.toString().padLeft(2, '0');
  return 'v${now.year}.${two(now.month)}.${two(now.day)}-'
      '${two(now.hour)}${two(now.minute)}${two(now.second)}';
}

bool isUnsafeGitBranchSelection(String branch) {
  return branch.trim().isEmpty ||
      branch.startsWith('-') ||
      branch.contains('\u0000') ||
      branch.contains('\n') ||
      branch.contains('\r');
}

String remoteTrackingLocalName(String branch) {
  final trimmed = branch.trim();
  final slash = trimmed.indexOf('/');
  if (slash <= 0 || slash == trimmed.length - 1) {
    return '';
  }
  final local = trimmed.substring(slash + 1).trim();
  if (local.isEmpty || local == 'HEAD' || local.endsWith('/HEAD')) {
    return '';
  }
  return local;
}

Future<({int ahead, int behind})> loadGitAheadBehind(
  String cwd,
  String upstream, {
  required Future<String> Function(String cwd, List<String> args) runGit,
}) async {
  if (upstream.trim().isEmpty) {
    return (ahead: 0, behind: 0);
  }
  var raw = '';
  try {
    raw = await runGit(
      cwd,
      ['rev-list', '--left-right', '--count', '${upstream.trim()}...HEAD'],
    );
  } catch (_) {
    raw = '';
  }
  final fields = raw.trim().split(RegExp(r'\s+'));
  if (fields.length < 2) {
    return (ahead: 0, behind: 0);
  }
  return (
    ahead: int.tryParse(fields[1]) ?? 0,
    behind: int.tryParse(fields[0]) ?? 0,
  );
}

Future<List<RuntimeGitBranch>> loadGitBranches(
  String cwd,
  String currentBranch, {
  required Future<String> Function(String cwd, List<String> args) runGit,
}) async {
  const format =
      '%(refname:short)%09%(refname)%09%(HEAD)%09%(upstream:short)%09%(objectname:short)%09%(subject)%09%(committerdate:relative)';
  var raw = '';
  try {
    raw = await runGit(cwd, [
      'for-each-ref',
      '--sort=-committerdate',
      '--format=$format',
      'refs/heads',
      'refs/remotes',
    ]);
  } catch (_) {
    raw = '';
  }
  final branches = <RuntimeGitBranch>[];
  final seen = <String>{};
  for (final line in raw.split('\n')) {
    final parts = line.split('\t');
    if (parts.isEmpty) {
      continue;
    }
    final name = parts[0].trim();
    if (name.isEmpty || name.endsWith('/HEAD') || seen.contains(name)) {
      continue;
    }
    seen.add(name);
    final refname = parts.length > 1 ? parts[1].trim() : '';
    final head = parts.length > 2 ? parts[2].trim() : '';
    branches.add(RuntimeGitBranch(
      name: name,
      current: name == currentBranch || head == '*',
      remote: refname.startsWith('refs/remotes/'),
      upstream: parts.length > 3 ? parts[3].trim() : '',
      commit: parts.length > 4 ? parts[4].trim() : '',
      subject: parts.length > 5 ? parts[5].trim() : '',
      ahead: 0,
      behind: 0,
      lastCommit: parts.length > 6 ? parts[6].trim() : '',
    ));
  }
  branches.sort((a, b) {
    if (a.current != b.current) {
      return a.current ? -1 : 1;
    }
    if (a.remote != b.remote) {
      return a.remote ? 1 : -1;
    }
    return a.name.toLowerCase().compareTo(b.name.toLowerCase());
  });
  return branches;
}

Future<_LocalGitStats> _loadGitStats(
  String cwd, {
  required Future<String> Function(String cwd, List<String> args) runGit,
}) async {
  var status = '';
  try {
    status = await runGit(cwd, ['status', '--porcelain=v1']);
  } catch (_) {
    status = '';
  }
  final changed = <String>{};
  for (final rawLine in status.split('\n')) {
    final line = rawLine.trimRight();
    if (line.length < 4) {
      continue;
    }
    var path = line.substring(3).trim();
    final renameIndex = path.indexOf(' -> ');
    if (renameIndex >= 0) {
      path = path.substring(renameIndex + 4).trim();
    }
    if (path.isNotEmpty) {
      changed.add(path);
    }
  }
  var added = 0;
  var removed = 0;
  for (final args in const [
    ['diff', '--numstat', '--'],
    ['diff', '--cached', '--numstat', '--'],
  ]) {
    var raw = '';
    try {
      raw = await runGit(cwd, args);
    } catch (_) {
      raw = '';
    }
    for (final line in raw.split('\n')) {
      final fields = line.split('\t');
      if (fields.length < 3) {
        continue;
      }
      added += int.tryParse(fields[0]) ?? 0;
      removed += int.tryParse(fields[1]) ?? 0;
      final path = fields.sublist(2).join('\t').trim();
      if (path.isNotEmpty) {
        changed.add(path);
      }
    }
  }
  return _LocalGitStats(
    dirty: status.trim().isNotEmpty,
    changedFiles: changed.length,
    added: added,
    removed: removed,
  );
}

Future<List<GitReviewComment>> readLocalGitReviewComments(String cwd) async {
  final file = io.File(localGitReviewCommentsPath(cwd));
  if (!await file.exists()) {
    return const [];
  }
  final raw = await file.readAsString();
  return parseGitReviewCommentsRaw(raw);
}

List<GitReviewComment> parseGitReviewCommentsRaw(String raw) {
  if (raw.trim().isEmpty) {
    return const [];
  }
  final decoded = jsonDecode(raw);
  final values = decoded is List
      ? decoded
      : decoded is Map
          ? _list(decoded['comments'])
          : const <Object?>[];
  final comments = values
      .map((item) => GitReviewComment.fromJson(_jsonMap(item)))
      .where((comment) => comment.body.trim().isNotEmpty)
      .toList();
  comments.sort((a, b) => b.createdAt.compareTo(a.createdAt));
  return comments;
}

Map<String, Object?> gitReviewCommentToJson(GitReviewComment comment) {
  return {
    'id': comment.id,
    'file': comment.file,
    'line': comment.line,
    'body': comment.body,
    'author': comment.author,
    'state': comment.state,
    'createdAt': comment.createdAt,
  };
}

Future<List<GitReviewComment>> appendLocalGitReviewComment(
  String cwd,
  GitReviewCommentDraft draft,
) async {
  final root =
      (await runLocalGit(cwd, ['rev-parse', '--show-toplevel'])).trim();
  final comments = await readLocalGitReviewComments(root);
  final now = DateTime.now().toUtc();
  comments.insert(
    0,
    GitReviewComment(
      id: 'comment-${now.microsecondsSinceEpoch}',
      file: draft.file.trim(),
      line: draft.line < 0 ? 0 : draft.line,
      body: draft.body.trim(),
      author: 'local',
      state: 'open',
      createdAt: now.toIso8601String(),
    ),
  );
  final file = io.File(localGitReviewCommentsPath(root));
  await file.parent.create(recursive: true);
  final encoded = const JsonEncoder.withIndent('  ').convert(
    comments.map(gitReviewCommentToJson).toList(),
  );
  await file.writeAsString('$encoded\n');
  return comments;
}

String shellQuote(String value) {
  if (value.isEmpty) {
    return "''";
  }
  return "'${value.replaceAll("'", "'\"'\"'")}'";
}

String gitPatchForApply(String rawPatch) {
  final normalized = rawPatch.replaceAll('\r\n', '\n');
  final lines = normalized.split('\n');
  final start = lines.indexWhere((line) {
    return line.startsWith('diff --git ') ||
        line.startsWith('--- ') ||
        line.startsWith('Index: ');
  });
  final patch =
      (start < 0 ? normalized : lines.sublist(start).join('\n')).trimRight();
  return patch.trim().isEmpty ? '' : '$patch\n';
}

String heredocDelimiterForPatch(String patch) {
  var delimiter = 'TASTECODE_TURN_PATCH';
  final lines = patch.split('\n').map((line) => line.trim()).toSet();
  var suffix = 0;
  while (lines.contains(delimiter)) {
    suffix++;
    delimiter = 'TASTECODE_TURN_PATCH_$suffix';
  }
  return delimiter;
}

String localGitReviewCommentsPath(String cwd) {
  final workspace = cwd.trim().isEmpty ? io.Directory.current.path : cwd.trim();
  return '${workspace.replaceAll(RegExp(r'[/\\]+$'), '')}/.tastecode/review-comments.json';
}

class _LocalGitStats {
  const _LocalGitStats({
    required this.dirty,
    required this.changedFiles,
    required this.added,
    required this.removed,
  });

  final bool dirty;
  final int changedFiles;
  final int added;
  final int removed;
}

class RuntimeEvent {
  RuntimeEvent(this.data);

  factory RuntimeEvent.fromJson(Map<String, dynamic> json) =>
      RuntimeEvent(json);

  factory RuntimeEvent.fromSseFrame(String frame) {
    var eventName = '';
    final dataLines = <String>[];
    for (final rawLine in frame.split('\n')) {
      final line = rawLine.trimRight();
      if (line.startsWith('event:')) {
        eventName = line.substring('event:'.length).trim();
      } else if (line.startsWith('data:')) {
        dataLines.add(line.substring('data:'.length).trimLeft());
      }
    }
    if (dataLines.isEmpty) {
      return RuntimeEvent({'type': eventName});
    }
    try {
      final map = _jsonMap(jsonDecode(dataLines.join('\n')));
      if (_string(map['type']).isEmpty && eventName.isNotEmpty) {
        map['type'] = eventName;
      }
      return RuntimeEvent.fromJson(map);
    } catch (_) {
      return RuntimeEvent({'type': eventName, 'text': dataLines.join('\n')});
    }
  }

  final Map<String, dynamic> data;

  int get seq => _int(data['seq']);
  String get type => _string(data['type']);
  String get text => _string(data['text']);
  String get reasoning => _string(data['reasoning'] ?? data['text']);
  String get error => _string(data['error']);
  String get finishReason => _string(
        data['finishReason'] ??
            data['finish_reason'] ??
            data['stopReason'] ??
            data['stop_reason'] ??
            data['reason'],
      );
  RuntimeTool? get tool => data['tool'] == null
      ? null
      : RuntimeTool.fromJson(_jsonMap(data['tool']));
  RuntimeAsk? get ask =>
      data['ask'] == null ? null : RuntimeAsk.fromJson(_jsonMap(data['ask']));
  RuntimeContext? get context => data['context'] == null
      ? null
      : RuntimeContext.fromJson(_jsonMap(data['context']));
  RuntimeTokenSpeed? get tokenSpeed => data['tokenSpeed'] == null
      ? null
      : RuntimeTokenSpeed.fromJson(_jsonMap(data['tokenSpeed']));
  RuntimeCompaction? get compaction => data['compaction'] == null
      ? null
      : RuntimeCompaction.fromJson(_jsonMap(data['compaction']));
  RuntimeWorkforce? get workforce => data['workforce'] == null
      ? null
      : RuntimeWorkforce.fromJson(_jsonMap(data['workforce']));
  RuntimeProvider? get provider => data['provider'] == null
      ? null
      : RuntimeProvider.fromJson(_jsonMap(data['provider']));
  RuntimeSuperpowerStatus? get superpower => data['superpower'] == null
      ? null
      : RuntimeSuperpowerStatus.fromJson(data['superpower']);
  RuntimeUIErrorSummary? get uiErrors => data['uiErrors'] == null
      ? null
      : RuntimeUIErrorSummary.fromJson(_jsonMap(data['uiErrors']));
  RightPanelCommand? get uiCommand {
    final raw = data['uiCommand'] ?? data['ui_command'];
    if (raw == null) {
      return null;
    }
    return RightPanelCommand.fromJson(_jsonMap(raw));
  }

  RuntimeSubmitResult? get result => data['result'] == null
      ? null
      : RuntimeSubmitResult.fromJson(_jsonMap(data['result']));
  TurnToolSummary? get turnSummary => parseTurnSummaryPayload(data);
}

class RuntimeUIErrorSummary {
  RuntimeUIErrorSummary({
    required this.count,
    required this.errors,
    required this.summary,
    required this.suggestedPrompt,
  });

  factory RuntimeUIErrorSummary.fromJson(Map<String, dynamic> json) {
    return RuntimeUIErrorSummary(
      count: _int(json['count']),
      errors: _list(json['errors'])
          .map((item) => RuntimeUIError.fromJson(_jsonMap(item)))
          .toList(),
      summary: _string(json['summary']),
      suggestedPrompt: _string(json['suggestedPrompt']),
    );
  }

  final int count;
  final List<RuntimeUIError> errors;
  final String summary;
  final String suggestedPrompt;
}

class RuntimeUIError {
  RuntimeUIError({
    required this.id,
    required this.kind,
    required this.message,
    required this.stack,
    required this.library,
    required this.context,
    required this.chatId,
    required this.route,
    required this.timestamp,
  });

  factory RuntimeUIError.fromJson(Map<String, dynamic> json) {
    return RuntimeUIError(
      id: _string(json['id']),
      kind: _string(json['kind']),
      message: _string(json['message']),
      stack: _string(json['stack']),
      library: _string(json['library']),
      context: _string(json['context']),
      chatId: _string(json['chatId']),
      route: _string(json['route']),
      timestamp: _string(json['timestamp']),
    );
  }

  final String id;
  final String kind;
  final String message;
  final String stack;
  final String library;
  final String context;
  final String chatId;
  final String route;
  final String timestamp;
}

class RuntimeTool {
  RuntimeTool({
    required this.id,
    required this.name,
    required this.input,
    required this.output,
    List<String>? imagePaths,
    List<String>? imageUrls,
    required this.isError,
    required this.running,
  })  : imagePaths = List<String>.unmodifiable(
          (imagePaths ?? const <String>[])
              .map((path) => path.trim())
              .where((path) => path.isNotEmpty),
        ),
        imageUrls = List<String>.unmodifiable(
          (imageUrls ?? const <String>[])
              .map((url) => url.trim())
              .where((url) => url.isNotEmpty),
        );

  factory RuntimeTool.fromJson(Map<String, dynamic> json) {
    return RuntimeTool(
      id: _string(json['id']),
      name: _string(json['name'], fallback: 'tool'),
      input: _string(json['input']),
      output: _string(json['output']),
      imagePaths: _stringList(json['imagePaths']).isNotEmpty
          ? _stringList(json['imagePaths'])
          : _stringList(json['image_paths']),
      imageUrls: _stringList(json['imageUrls']).isNotEmpty
          ? _stringList(json['imageUrls'])
          : _stringList(json['image_urls']),
      isError: _bool(json['isError'] ?? json['is_error']),
      running: _bool(json['running']),
    );
  }

  final String id;
  final String name;
  final String input;
  final String output;
  final List<String> imagePaths;
  final List<String> imageUrls;
  final bool isError;
  final bool running;

  String get key => id.isEmpty ? name : id;
  bool get hasImageAssets => imagePaths.isNotEmpty || imageUrls.isNotEmpty;

  String get displayName {
    final meta = summarizeToolInput(input);
    return meta.isEmpty ? name : '$name $meta';
  }

  String get shortOutput {
    final trimmed = output.trim().replaceAll(RegExp(r'\s+'), ' ');
    if (trimmed.isEmpty) {
      return '';
    }
    return trimmed.length > 42 ? '${trimmed.substring(0, 42)}...' : trimmed;
  }

  RuntimeTool copyWith({
    String? id,
    String? name,
    String? input,
    String? output,
    List<String>? imagePaths,
    List<String>? imageUrls,
    bool? isError,
    bool? running,
  }) {
    return RuntimeTool(
      id: id ?? this.id,
      name: name ?? this.name,
      input: input ?? this.input,
      output: output ?? this.output,
      imagePaths: imagePaths ?? this.imagePaths,
      imageUrls: imageUrls ?? this.imageUrls,
      isError: isError ?? this.isError,
      running: running ?? this.running,
    );
  }

  RuntimeTool summaryOnly() {
    return RuntimeTool(
      id: id,
      name: name,
      input: '',
      output: '',
      isError: isError,
      running: running,
    );
  }
}

RuntimeTool mergeRuntimeTool(RuntimeTool? previous, RuntimeTool incoming) {
  if (previous == null) {
    return incoming;
  }
  final incomingOutput = incoming.output.trim();
  final incomingStaleTimeout = isStaleToolTimeoutOutput(incoming.output);
  final previousStaleTimeout = isStaleToolTimeoutOutput(previous.output);
  var output = incomingOutput.isNotEmpty ? incoming.output : previous.output;
  var isError = incoming.isError;
  var running = incoming.running;
  if (incomingStaleTimeout &&
      !previousStaleTimeout &&
      previous.output.trim().isNotEmpty) {
    output = previous.output;
    isError = previous.isError;
    running = previous.running;
  } else if (!incoming.isError &&
      incomingOutput.isEmpty &&
      previousStaleTimeout) {
    output = '';
  }
  return RuntimeTool(
    id: incoming.id.isNotEmpty ? incoming.id : previous.id,
    name: incoming.name.isNotEmpty && incoming.name != 'tool'
        ? incoming.name
        : previous.name,
    input: incoming.input.trim().isNotEmpty ? incoming.input : previous.input,
    output: output,
    imagePaths: incoming.imagePaths.isNotEmpty
        ? incoming.imagePaths
        : previous.imagePaths,
    imageUrls:
        incoming.imageUrls.isNotEmpty ? incoming.imageUrls : previous.imageUrls,
    isError: isError,
    running: running,
  );
}

bool isStaleToolTimeoutOutput(String raw) {
  final trimmed = raw.trim();
  if (trimmed.isEmpty) {
    return false;
  }
  final parsed = _decodeToolMap(trimmed);
  if (parsed.isNotEmpty) {
    if (_bashOutputLooksFailedDespiteLegacyTimeout(parsed)) {
      return false;
    }
    final reason = _string(parsed['returnCodeInterpretation'],
            fallback: _string(parsed['return_code_interpretation']))
        .trim()
        .toLowerCase();
    return _bool(parsed['interrupted']) && _isLegacyTimeoutReason(reason);
  }
  if (_toolFailureEvidenceTextLooksLikeFailure(trimmed)) {
    return false;
  }
  final lower = trimmed.toLowerCase();
  if (lower.contains('command interrupted: timeout') ||
      lower.contains('command interrupted: idle_timeout') ||
      lower.contains('command exceeded timeout')) {
    return true;
  }
  return false;
}

class EmbeddedTerminalSession {
  EmbeddedTerminalSession({
    required this.id,
    required this.name,
    required this.cwd,
  })  : terminal = Terminal(
          maxLines: 10000,
          platform: currentTerminalTargetPlatform(),
        ),
        controller = TerminalController();

  final String id;
  final String name;
  final String cwd;
  final Terminal terminal;
  final TerminalController controller;

  io.WebSocket? _socket;
  StreamSubscription<dynamic>? _socketSubscription;
  bool running = false;
  bool _disposed = false;
  String title = '';

  Future<void> connect(
    TasteCodeApi api, {
    required ValueChanged<int> onExit,
  }) async {
    final socket = await io.WebSocket.connect(
      api.terminalWebSocketUri(id).toString(),
      headers: api.webSocketHeaders,
    );
    if (_disposed) {
      await socket.close();
      return;
    }
    _socket = socket;
    running = true;
    terminal.onTitleChange = (value) {
      title = value;
    };
    terminal.onOutput = (data) {
      _send({'type': 'input', 'data': data});
    };
    terminal.onResize = (width, height, pixelWidth, pixelHeight) {
      _send({'type': 'resize', 'cols': width, 'rows': height});
    };
    _socketSubscription = socket.listen(
      (message) {
        _handleMessage(message, onExit);
      },
      onError: (Object error) {
        if (_disposed) {
          return;
        }
        running = false;
        terminal.write('\r\n[terminal disconnected]\r\n');
        onExit(-1);
      },
      onDone: () {
        if (_disposed || !running) {
          return;
        }
        running = false;
        onExit(-1);
      },
    );
  }

  void _handleMessage(Object? message, ValueChanged<int> onExit) {
    final text = message is String
        ? message
        : message is List<int>
            ? utf8.decode(message)
            : '';
    if (text.isEmpty) {
      return;
    }
    final Map<String, dynamic> decoded;
    try {
      decoded = _jsonMap(jsonDecode(text));
    } catch (_) {
      return;
    }
    final type = _string(decoded['type']);
    switch (type) {
      case 'output':
        terminal.write(_string(decoded['data']));
        break;
      case 'exit':
        final code = _int(decoded['exitCode']);
        running = false;
        terminal.onOutput = null;
        terminal.write('\r\n[process exited with code $code]\r\n');
        onExit(code);
        break;
      case 'error':
        final error = _string(decoded['error'], fallback: 'terminal error');
        terminal.write('\r\n[$error]\r\n');
        break;
    }
  }

  void _send(Map<String, Object?> message) {
    final socket = _socket;
    if (socket == null || socket.readyState != io.WebSocket.open) {
      return;
    }
    socket.add(jsonEncode(message));
  }

  void clear() {
    terminal.buffer.clear();
    terminal.buffer.setCursor(0, 0);
  }

  void dispose() {
    _disposed = true;
    terminal.onOutput = null;
    terminal.onResize = null;
    unawaited(_socketSubscription?.cancel());
    unawaited(_socket?.close());
    running = false;
  }
}

TerminalTargetPlatform currentTerminalTargetPlatform() {
  if (io.Platform.isMacOS) {
    return TerminalTargetPlatform.macos;
  }
  if (io.Platform.isLinux) {
    return TerminalTargetPlatform.linux;
  }
  if (!kIsWeb && io.Platform.isWindows) {
    return TerminalTargetPlatform.windows;
  }
  return TerminalTargetPlatform.unknown;
}

class RuntimeTerminal {
  RuntimeTerminal({
    required this.id,
    required this.name,
    required this.cwd,
    required this.history,
  });

  factory RuntimeTerminal.fromJson(Map<String, dynamic> json) {
    return RuntimeTerminal(
      id: _string(json['id']),
      name: _string(json['name'], fallback: 'Terminal'),
      cwd: _string(json['cwd']),
      history: _list(json['history'])
          .map((item) => TerminalEvent.fromJson(_jsonMap(item)))
          .toList(),
    );
  }

  final String id;
  final String name;
  final String cwd;
  final List<TerminalEvent> history;

  RuntimeTerminal withEvent(TerminalEvent event) {
    return RuntimeTerminal(
      id: id,
      name: name,
      cwd: cwd,
      history: [...history, event],
    );
  }

  RuntimeTerminal cleared() {
    return RuntimeTerminal(
      id: id,
      name: name,
      cwd: cwd,
      history: const [],
    );
  }
}

class TerminalEvent {
  TerminalEvent({
    required this.command,
    required this.output,
    required this.exitCode,
    required this.durationMs,
    required this.error,
  });

  factory TerminalEvent.fromJson(Map<String, dynamic> json) {
    return TerminalEvent(
      command: _string(json['command']),
      output: _string(json['output']),
      exitCode: _int(json['exitCode']),
      durationMs: _int(json['durationMs']),
      error: _string(json['error']),
    );
  }

  final String command;
  final String output;
  final int exitCode;
  final int durationMs;
  final String error;
}

class RuntimeLogSnapshot {
  RuntimeLogSnapshot({
    required this.sources,
    required this.lines,
    required this.error,
    required this.scope,
  });

  factory RuntimeLogSnapshot.fromJson(Map<String, dynamic> json) {
    return RuntimeLogSnapshot(
      sources: _list(json['sources'])
          .map((item) => RuntimeLogSource.fromJson(_jsonMap(item)))
          .toList(),
      lines: _list(json['lines'])
          .map((item) => RuntimeLogEntry.fromJson(_jsonMap(item)))
          .toList()
          .sortedByLatestTimestamp(),
      error: _string(json['error']),
      scope: RuntimeLogScope.fromJson(_jsonMap(json['scope'])),
    );
  }

  factory RuntimeLogSnapshot.endpointUnavailable() {
    return RuntimeLogSnapshot(
      sources: const [],
      lines: const [],
      error:
          'Developer log endpoint is not available in the running TasteCode backend.',
      scope: RuntimeLogScope.empty(),
    );
  }

  final List<RuntimeLogSource> sources;
  final List<RuntimeLogEntry> lines;
  final String error;
  final RuntimeLogScope scope;
}

class RuntimeLogScope {
  const RuntimeLogScope({
    required this.chatId,
    required this.sessionId,
    required this.workspace,
  });

  factory RuntimeLogScope.fromJson(Map<String, dynamic> json) {
    return RuntimeLogScope(
      chatId: _string(json['chatId']),
      sessionId: _string(json['sessionId']),
      workspace: _string(json['workspace']),
    );
  }

  factory RuntimeLogScope.empty() {
    return const RuntimeLogScope(chatId: '', sessionId: '', workspace: '');
  }

  final String chatId;
  final String sessionId;
  final String workspace;
}

class RuntimeLogSource {
  RuntimeLogSource({
    required this.kind,
    required this.path,
    required this.exists,
    required this.size,
    required this.modified,
    required this.error,
  });

  factory RuntimeLogSource.fromJson(Map<String, dynamic> json) {
    return RuntimeLogSource(
      kind: _string(json['kind'], fallback: 'log'),
      path: _string(json['path']),
      exists: _bool(json['exists']),
      size: _int(json['size']),
      modified: _string(json['modified']),
      error: _string(json['error']),
    );
  }

  final String kind;
  final String path;
  final bool exists;
  final int size;
  final String modified;
  final String error;
}

class RuntimeLogEntry {
  RuntimeLogEntry({
    required this.kind,
    required this.source,
    required this.timestamp,
    required this.level,
    required this.message,
    this.chatId = '',
    this.sessionId = '',
    this.error = '',
    this.fields = const {},
    required this.line,
  });

  factory RuntimeLogEntry.fromJson(Map<String, dynamic> json) {
    return RuntimeLogEntry(
      kind: _string(json['kind'], fallback: 'log'),
      source: _string(json['source']),
      timestamp: _string(json['timestamp']),
      level: _string(json['level']),
      message: _string(json['message']),
      chatId: _string(json['chatId']),
      sessionId: _string(json['sessionId']),
      error: _string(json['error']),
      fields: _stringMap(json['fields']),
      line: _string(json['line']),
    );
  }

  final String kind;
  final String source;
  final String timestamp;
  final String level;
  final String message;
  final String chatId;
  final String sessionId;
  final String error;
  final Map<String, String> fields;
  final String line;
}

extension RuntimeLogEntryListSorting on List<RuntimeLogEntry> {
  List<RuntimeLogEntry> sortedByLatestTimestamp() {
    final indexed = this.indexed.toList();
    indexed.sort((left, right) {
      final leftTime = _runtimeLogTimestampSortValue(left.$2.timestamp);
      final rightTime = _runtimeLogTimestampSortValue(right.$2.timestamp);
      final timeOrder = rightTime.compareTo(leftTime);
      if (timeOrder != 0) {
        return timeOrder;
      }
      return left.$1.compareTo(right.$1);
    });
    return indexed.map((item) => item.$2).toList();
  }
}

int _runtimeLogTimestampSortValue(String value) {
  final parsed = DateTime.tryParse(value);
  if (parsed == null) {
    return -1;
  }
  return parsed.toUtc().microsecondsSinceEpoch;
}

bool developerLogMatchesLevelFilter(
  RuntimeLogEntry entry,
  Set<String> levels,
) {
  if (levels.isEmpty) {
    return true;
  }
  final displayLevel = entry.level.trim().isEmpty ? entry.kind : entry.level;
  return levels.contains(normalizeDeveloperLogLevel(displayLevel));
}

String normalizeDeveloperLogLevel(String level) {
  final normalized = level.trim().toLowerCase();
  if (normalized.contains('error') || normalized == 'err') {
    return 'error';
  }
  if (normalized.contains('warn')) {
    return 'warning';
  }
  if (normalized.contains('info') || normalized.contains('infor')) {
    return 'info';
  }
  return normalized;
}

class RuntimeAsk {
  RuntimeAsk({
    required this.id,
    required this.question,
    required this.options,
    required this.multiple,
  });

  factory RuntimeAsk.fromJson(Map<String, dynamic> json) {
    return RuntimeAsk(
      id: _string(json['id']),
      question: _string(json['question']),
      options: _askOptionList(json),
      multiple: _bool(json['multiple']),
    );
  }

  final String id;
  final String question;
  final List<String> options;
  final bool multiple;
  bool answered = false;
  String answer = '';
  String? error;
}

class RuntimeContext {
  RuntimeContext({
    required int used,
    required this.max,
    int? rawUsed,
    bool overLimit = false,
  })  : rawUsed = rawUsed ?? used,
        used = displayContextUsed(used: used, max: max),
        overLimit = overLimit || (max > 0 && used > max);

  factory RuntimeContext.fromJson(Map<String, dynamic> json) {
    final used = _int(json['used']);
    final max = _int(json['max']);
    final rawUsed = _int(json['rawUsed']);
    return RuntimeContext(
      used: used,
      max: max,
      rawUsed: rawUsed > 0 ? rawUsed : null,
      overLimit: _bool(json['overLimit']),
    );
  }

  final int used;
  final int max;
  final int rawUsed;
  final bool overLimit;

  int get displayUsed => used;
}

class RuntimeTokenSpeed {
  RuntimeTokenSpeed({
    required this.outputTokens,
    required this.tokensPerSecond,
    required this.promptProcessingMs,
    required this.timeToFirstTokenMs,
    required this.decodeMs,
  });

  factory RuntimeTokenSpeed.fromJson(Map<String, dynamic> json) {
    return RuntimeTokenSpeed(
      outputTokens: _int(json['outputTokens']),
      tokensPerSecond: _double(json['tokensPerSecond']),
      promptProcessingMs: _int(json['promptProcessingMs']),
      timeToFirstTokenMs: _int(json['timeToFirstTokenMs']),
      decodeMs: _int(json['decodeMs']),
    );
  }

  final int outputTokens;
  final double tokensPerSecond;
  final int promptProcessingMs;
  final int timeToFirstTokenMs;
  final int decodeMs;
}

class RuntimeCompaction {
  RuntimeCompaction({
    this.reason = '',
    this.taskKind = '',
    this.backupId = '',
    this.removedMessageCount = 0,
    this.beforeTokens = 0,
    required this.afterTokens,
  });

  factory RuntimeCompaction.fromJson(Map<String, dynamic> json) {
    return RuntimeCompaction(
      reason: _string(json['reason']),
      taskKind: _string(json['taskKind'] ?? json['task_kind']),
      backupId: _string(json['backupId'] ?? json['backup_id']),
      removedMessageCount:
          _int(json['removedMessageCount'] ?? json['removed_message_count']),
      beforeTokens: _int(json['beforeTokens'] ?? json['before_tokens']),
      afterTokens: _int(json['afterTokens'] ?? json['after_tokens']),
    );
  }

  final String reason;
  final String taskKind;
  final String backupId;
  final int removedMessageCount;
  final int beforeTokens;
  final int afterTokens;
}

class RuntimeProvider {
  RuntimeProvider({
    required this.model,
    required this.provider,
    required this.contextMax,
  });

  factory RuntimeProvider.fromJson(Map<String, dynamic> json) {
    return RuntimeProvider(
      model: _string(json['model']),
      provider: _string(json['provider']),
      contextMax: _int(json['contextMax']),
    );
  }

  final String model;
  final String provider;
  final int contextMax;
}

class RuntimeSubmitResult {
  RuntimeSubmitResult({
    required this.output,
    required this.tools,
    required this.context,
    required this.provider,
    required this.turnSummary,
  });

  factory RuntimeSubmitResult.fromJson(Map<String, dynamic> json) {
    return RuntimeSubmitResult(
      output: _string(json['output']),
      tools: _list(json['tools'])
          .map((item) => RuntimeTool.fromJson(_jsonMap(item)))
          .toList(),
      context: RuntimeContext.fromJson(_jsonMap(json['context'])),
      provider: json['provider'] == null
          ? null
          : RuntimeProvider.fromJson(_jsonMap(json['provider'])),
      turnSummary: parseTurnSummaryPayload(json),
    );
  }

  final String output;
  final List<RuntimeTool> tools;
  final RuntimeContext context;
  final RuntimeProvider? provider;
  final TurnToolSummary? turnSummary;
}

class WorkforceLedgerPruneRequest {
  const WorkforceLedgerPruneRequest({
    required this.workspaceRoot,
    this.teamId,
    this.agentId,
    this.type,
    this.before,
    this.keepLast,
    this.dryRun = true,
  });

  final String workspaceRoot;
  final String? teamId;
  final String? agentId;
  final String? type;
  final DateTime? before;
  final int? keepLast;
  final bool dryRun;

  Map<String, dynamic> toJson() {
    final trimmedWorkspace = workspaceRoot.trim();
    final trimmedTeamId = teamId?.trim() ?? '';
    final trimmedAgentId = agentId?.trim() ?? '';
    final trimmedType = type?.trim() ?? '';
    return <String, dynamic>{
      if (trimmedWorkspace.isNotEmpty) 'workspace_root': trimmedWorkspace,
      if (trimmedTeamId.isNotEmpty) 'team_id': trimmedTeamId,
      if (trimmedAgentId.isNotEmpty) 'agent_id': trimmedAgentId,
      if (trimmedType.isNotEmpty) 'type': trimmedType,
      if (before != null) 'before': before!.toUtc().toIso8601String(),
      if ((keepLast ?? 0) > 0) 'keep_last': keepLast,
      'dry_run': dryRun,
    };
  }
}

class WorkforceLedgerPruneResult {
  WorkforceLedgerPruneResult({
    required this.path,
    required this.totalEvents,
    required this.prunedEvents,
    required this.keptEvents,
    required this.dryRun,
  });

  factory WorkforceLedgerPruneResult.fromJson(Map<String, dynamic> json) {
    return WorkforceLedgerPruneResult(
      path: _string(json['path']),
      totalEvents: _int(json['total_events'] ?? json['totalEvents']),
      prunedEvents: _int(json['pruned_events'] ?? json['prunedEvents']),
      keptEvents: _int(json['kept_events'] ?? json['keptEvents']),
      dryRun: _bool(json['dry_run'] ?? json['dryRun']),
    );
  }

  final String path;
  final int totalEvents;
  final int prunedEvents;
  final int keptEvents;
  final bool dryRun;
}

class WorkforceLedgerPruneResponse {
  WorkforceLedgerPruneResponse({
    required this.source,
    required this.workspaceRoot,
    required this.path,
    required this.result,
    required this.workforce,
    required this.count,
  });

  factory WorkforceLedgerPruneResponse.fromJson(Map<String, dynamic> json) {
    final snapshot = _jsonMap(json['snapshot']);
    return WorkforceLedgerPruneResponse(
      source: _string(json['source']),
      workspaceRoot: _string(json['workspace_root'] ?? json['workspaceRoot']),
      path: _string(json['path']),
      result: WorkforceLedgerPruneResult.fromJson(_jsonMap(json['result'])),
      workforce: RuntimeWorkforce.fromJson({
        ...snapshot,
        if (_string(json['source']).trim().isNotEmpty)
          'source': _string(json['source']),
      }),
      count: _int(json['count']),
    );
  }

  final String source;
  final String workspaceRoot;
  final String path;
  final WorkforceLedgerPruneResult result;
  final RuntimeWorkforce workforce;
  final int count;
}

class RuntimeWorkforce {
  RuntimeWorkforce({
    required this.source,
    required this.teams,
    required this.agents,
  });

  factory RuntimeWorkforce.fromJson(Map<String, dynamic> json) {
    return RuntimeWorkforce(
      source: _string(json['source']),
      teams: _list(json['teams'])
          .map((item) => RuntimeWorkforceTeam.fromJson(_jsonMap(item)))
          .where(
              (team) => team.teamId.trim().isNotEmpty || team.agents.isNotEmpty)
          .toList(),
      agents: _list(json['agents'])
          .map((item) => RuntimeWorkforceAgent.fromJson(_jsonMap(item)))
          .where((agent) => agent.agentId.trim().isNotEmpty)
          .toList(),
    );
  }

  final String source;
  final List<RuntimeWorkforceTeam> teams;
  final List<RuntimeWorkforceAgent> agents;

  int get totalAgents {
    final nested = teams.fold<int>(0, (total, team) => total + team.agentCount);
    return nested + agents.length;
  }

  int get failedAgents {
    final nested = teams.fold<int>(0, (total, team) {
      final failedLines = team.agents
          .where((agent) => normalizeWorkforceStatus(agent.status) == 'failed')
          .length;
      return total + math.max(team.summary.failed, failedLines);
    });
    final standalone = agents
        .where((agent) => normalizeWorkforceStatus(agent.status) == 'failed')
        .length;
    return nested + standalone;
  }

  bool get isEmpty => teams.isEmpty && agents.isEmpty;

  bool get hasActiveAgents {
    for (final team in teams) {
      if (team.orchestration.isActive) {
        return true;
      }
      if (isActiveWorkforceStatus(team.status)) {
        return true;
      }
      for (final agent in team.agents) {
        if (isActiveWorkforceStatus(agent.status)) {
          return true;
        }
      }
    }
    for (final agent in agents) {
      if (isActiveWorkforceStatus(agent.status)) {
        return true;
      }
    }
    return false;
  }

  RuntimeWorkforce filterToTracked(RuntimeWorkforce tracked) {
    final trackedTeamIds = <String>{};
    final trackedAgentIds = <String>{};
    for (final team in tracked.teams) {
      final teamId = team.teamId.trim();
      if (teamId.isNotEmpty) {
        trackedTeamIds.add(teamId);
      }
      for (final agent in team.agents) {
        final agentId = agent.agentId.trim();
        if (agentId.isNotEmpty) {
          trackedAgentIds.add(agentId);
        }
      }
    }
    for (final agent in tracked.agents) {
      final agentId = agent.agentId.trim();
      if (agentId.isNotEmpty) {
        trackedAgentIds.add(agentId);
      }
    }
    if (trackedTeamIds.isEmpty && trackedAgentIds.isEmpty) {
      return RuntimeWorkforce(
          source: source, teams: const [], agents: const []);
    }

    final includedAgentIds = <String>{};
    final filteredTeams = <RuntimeWorkforceTeam>[];
    for (final team in teams) {
      final teamId = team.teamId.trim();
      if (teamId.isNotEmpty && trackedTeamIds.contains(teamId)) {
        filteredTeams.add(team);
        for (final agent in team.agents) {
          final agentId = agent.agentId.trim();
          if (agentId.isNotEmpty) {
            includedAgentIds.add(agentId);
          }
        }
        continue;
      }
      final teamAgents = team.agents
          .where((agent) => trackedAgentIds.contains(agent.agentId.trim()))
          .toList(growable: false);
      if (teamAgents.isEmpty) {
        continue;
      }
      filteredTeams.add(team.copyWith(
        agentCount: teamAgents.length,
        summary: RuntimeWorkforceSummary.fromAgents(teamAgents),
        agents: teamAgents,
      ));
      for (final agent in teamAgents) {
        final agentId = agent.agentId.trim();
        if (agentId.isNotEmpty) {
          includedAgentIds.add(agentId);
        }
      }
    }

    final filteredAgents = agents.where((agent) {
      final agentId = agent.agentId.trim();
      return agentId.isNotEmpty &&
          trackedAgentIds.contains(agentId) &&
          !includedAgentIds.contains(agentId);
    }).toList(growable: false);

    return RuntimeWorkforce(
      source: source,
      teams: filteredTeams,
      agents: filteredAgents,
    );
  }
}

class RuntimeWorkforceTeam {
  RuntimeWorkforceTeam({
    required this.teamId,
    required this.name,
    required this.status,
    required this.taskCount,
    required this.agentCount,
    required this.summary,
    required this.orchestration,
    required this.agents,
  });

  factory RuntimeWorkforceTeam.fromJson(Map<String, dynamic> json) {
    final agentItems = <Object?>[
      ..._list(json['Agents']),
      ..._list(json['agents']),
    ];
    final agents = agentItems
        .map((item) => RuntimeWorkforceAgent.fromJson(_jsonMap(item)))
        .where((agent) => agent.agentId.trim().isNotEmpty)
        .toList();
    final agentCount = _int(
      json['AgentCount'] ?? json['agentCount'] ?? json['agent_count'],
      fallback: agents.length,
    );
    final orchestration = RuntimeWorkforceOrchestration.fromJson(
        _jsonMap(json['Orchestration'] ?? json['orchestration']));
    var status =
        normalizeWorkforceStatus(_string(json['Status'] ?? json['status']));
    if (orchestration.isActive) {
      status = 'running';
    } else if (orchestration.isFailed && status != 'completed') {
      status = 'failed';
    }
    return RuntimeWorkforceTeam(
      teamId: _string(
          json['TeamID'] ?? json['teamId'] ?? json['team_id'] ?? json['id']),
      name: _string(json['Name'] ?? json['name']),
      status: status,
      taskCount:
          _int(json['TaskCount'] ?? json['taskCount'] ?? json['task_count']),
      agentCount: agentCount <= 0 ? agents.length : agentCount,
      summary: RuntimeWorkforceSummary.fromJson(
          _jsonMap(json['Summary'] ?? json['summary'])),
      orchestration: orchestration,
      agents: agents,
    );
  }

  final String teamId;
  final String name;
  final String status;
  final int taskCount;
  final int agentCount;
  final RuntimeWorkforceSummary summary;
  final RuntimeWorkforceOrchestration orchestration;
  final List<RuntimeWorkforceAgent> agents;

  RuntimeWorkforceTeam copyWith({
    String? teamId,
    String? name,
    String? status,
    int? taskCount,
    int? agentCount,
    RuntimeWorkforceSummary? summary,
    RuntimeWorkforceOrchestration? orchestration,
    List<RuntimeWorkforceAgent>? agents,
  }) {
    return RuntimeWorkforceTeam(
      teamId: teamId ?? this.teamId,
      name: name ?? this.name,
      status: status ?? this.status,
      taskCount: taskCount ?? this.taskCount,
      agentCount: agentCount ?? this.agentCount,
      summary: summary ?? this.summary,
      orchestration: orchestration ?? this.orchestration,
      agents: agents ?? this.agents,
    );
  }

  String get displayName {
    if (name.trim().isNotEmpty) {
      return name.trim();
    }
    if (teamId.trim().isNotEmpty) {
      return teamId.trim();
    }
    return 'team';
  }

  int get totalAgents => agentCount <= 0 ? agents.length : agentCount;
}

class RuntimeWorkforceOrchestration {
  RuntimeWorkforceOrchestration({
    required this.status,
    required this.activity,
    required this.resultSummary,
    required this.resultFile,
    required this.error,
    required this.verificationStatus,
    required this.mergedCount,
    required this.skippedCount,
  });

  factory RuntimeWorkforceOrchestration.fromJson(Map<String, dynamic> json) {
    final verification = _jsonMap(json['Verification'] ?? json['verification']);
    return RuntimeWorkforceOrchestration(
      status:
          normalizeWorkforceStatus(_string(json['Status'] ?? json['status'])),
      activity: _string(json['CurrentActivity'] ??
          json['currentActivity'] ??
          json['current_activity'] ??
          json['activity']),
      resultSummary: _string(json['ResultSummary'] ??
          json['resultSummary'] ??
          json['result_summary'] ??
          json['summary']),
      resultFile: _string(
          json['ResultFile'] ?? json['resultFile'] ?? json['result_file']),
      error: _string(json['Error'] ?? json['error']),
      verificationStatus: normalizeWorkforceStatus(
          _string(verification['Status'] ?? verification['status'])),
      mergedCount: _list(json['MergedBranches'] ??
              json['mergedBranches'] ??
              json['merged_branches'])
          .length,
      skippedCount: _list(json['SkippedBranches'] ??
              json['skippedBranches'] ??
              json['skipped_branches'])
          .length,
    );
  }

  final String status;
  final String activity;
  final String resultSummary;
  final String resultFile;
  final String error;
  final String verificationStatus;
  final int mergedCount;
  final int skippedCount;

  bool get isActive {
    return status == 'waiting' ||
        status == 'recovering' ||
        status == 'merging' ||
        status == 'verifying' ||
        status == 'synthesizing';
  }

  bool get isTerminalSuccess {
    return status == 'completed' || status == 'done' || status == 'success';
  }

  bool get isFailed =>
      status == 'failed' || (!isTerminalSuccess && error.trim().isNotEmpty);

  bool get isEmpty {
    return status.trim().isEmpty &&
        activity.trim().isEmpty &&
        resultSummary.trim().isEmpty &&
        resultFile.trim().isEmpty &&
        error.trim().isEmpty &&
        verificationStatus.trim().isEmpty &&
        mergedCount == 0 &&
        skippedCount == 0;
  }

  String get displayText {
    if (activity.trim().isNotEmpty) {
      return activity.trim();
    }
    if (isFailed) {
      return error.trim().isNotEmpty ? error.trim() : 'coordination failed';
    }
    if (resultSummary.trim().isNotEmpty) {
      return resultSummary.trim();
    }
    if (status.trim().isNotEmpty) {
      return status.trim();
    }
    return '';
  }
}

class RuntimeWorkforceSummary {
  RuntimeWorkforceSummary({
    required this.running,
    required this.completed,
    required this.failed,
    required this.unknown,
  });

  factory RuntimeWorkforceSummary.fromJson(Map<String, dynamic> json) {
    return RuntimeWorkforceSummary(
      running: _int(json['Running'] ?? json['running']),
      completed: _int(json['Completed'] ?? json['completed']),
      failed: _int(json['Failed'] ?? json['failed']),
      unknown: _int(json['Unknown'] ?? json['unknown']),
    );
  }

  factory RuntimeWorkforceSummary.fromAgents(
      List<RuntimeWorkforceAgent> agents) {
    var running = 0;
    var completed = 0;
    var failed = 0;
    var unknown = 0;
    for (final agent in agents) {
      final status = normalizeWorkforceStatus(agent.status);
      if (agent.error.trim().isNotEmpty ||
          agent.blocker.trim().isNotEmpty ||
          status == 'failed' ||
          status == 'error') {
        failed++;
      } else if (isActiveWorkforceStatus(status)) {
        running++;
      } else if (status == 'completed' ||
          status == 'complete' ||
          status == 'done') {
        completed++;
      } else {
        unknown++;
      }
    }
    return RuntimeWorkforceSummary(
      running: running,
      completed: completed,
      failed: failed,
      unknown: unknown,
    );
  }

  final int running;
  final int completed;
  final int failed;
  final int unknown;
}

class RuntimeWorkforceAgent {
  RuntimeWorkforceAgent({
    required this.agentId,
    required this.name,
    required this.status,
    required this.activity,
    required this.responsibility,
    required this.model,
    required this.provider,
    required this.workspaceMode,
    required this.error,
    required this.blocker,
    required this.derivedState,
    required this.resultSummary,
    required this.resultDetail,
    required this.conversation,
    required this.fullConversation,
  });

  factory RuntimeWorkforceAgent.fromJson(Map<String, dynamic> json) {
    final error = _string(json['Error'] ?? json['error']);
    final blocker = _workforceBlockerText(json['Blocker'] ??
        json['blocker'] ??
        json['CurrentBlocker'] ??
        json['currentBlocker'] ??
        json['current_blocker']);
    final rawStatus =
        normalizeWorkforceStatus(_string(json['Status'] ?? json['status']));
    return RuntimeWorkforceAgent(
      agentId: _string(
          json['AgentID'] ?? json['agentId'] ?? json['agent_id'] ?? json['id']),
      name: _string(json['Name'] ?? json['name']),
      status: error.trim().isNotEmpty || blocker.trim().isNotEmpty
          ? 'failed'
          : rawStatus,
      activity: _string(json['Activity'] ??
          json['activity'] ??
          json['currentActivity'] ??
          json['current_activity']),
      responsibility: _string(json['Responsibility'] ?? json['responsibility']),
      model: _string(json['Model'] ?? json['model']),
      provider: _string(json['Provider'] ?? json['provider']),
      workspaceMode: _string(json['WorkspaceMode'] ??
          json['workspaceMode'] ??
          json['workspace_mode']),
      error: error,
      blocker: blocker,
      derivedState: _string(json['DerivedState'] ??
          json['derivedState'] ??
          json['derived_state']),
      resultSummary: _string(json['ResultSummary'] ??
          json['resultSummary'] ??
          json['result_summary'] ??
          json['result']),
      resultDetail: _string(json['ResultDetail'] ??
          json['resultDetail'] ??
          json['result_detail'] ??
          json['fullResult'] ??
          json['full_result']),
      conversation: _list(json['Conversation'] ?? json['conversation'])
          .map((item) =>
              RuntimeWorkforceConversationLine.fromJson(_jsonMap(item)))
          .where((line) => line.text.trim().isNotEmpty)
          .toList(),
      fullConversation: _list(json['FullConversation'] ??
              json['fullConversation'] ??
              json['full_conversation'])
          .map((item) =>
              RuntimeWorkforceConversationLine.fromJson(_jsonMap(item)))
          .where((line) => line.text.trim().isNotEmpty)
          .toList(),
    );
  }

  final String agentId;
  final String name;
  final String status;
  final String activity;
  final String responsibility;
  final String model;
  final String provider;
  final String workspaceMode;
  final String error;
  final String blocker;
  final String derivedState;
  final String resultSummary;
  final String resultDetail;
  final List<RuntimeWorkforceConversationLine> conversation;
  final List<RuntimeWorkforceConversationLine> fullConversation;

  List<RuntimeWorkforceConversationLine> get detailConversation {
    return fullConversation.isNotEmpty ? fullConversation : conversation;
  }

  String get detailResult {
    return resultDetail.trim().isNotEmpty ? resultDetail : resultSummary;
  }

  bool get hasDetailActivity {
    return detailConversation.isNotEmpty ||
        detailResult.trim().isNotEmpty ||
        activity.trim().isNotEmpty ||
        error.trim().isNotEmpty ||
        blocker.trim().isNotEmpty;
  }

  String get displayName {
    for (final value in [name, responsibility, agentId]) {
      final trimmed = value.trim();
      if (trimmed.isNotEmpty) {
        return trimmed;
      }
    }
    return 'agent';
  }
}

String _workforceBlockerText(Object? value) {
  final map = _jsonMap(value);
  if (map.isNotEmpty) {
    final kind = _string(map['class'] ?? map['type'] ?? map['kind']);
    final message = _string(map['message'] ?? map['detail'] ?? map['reason']);
    if (kind.isNotEmpty && message.isNotEmpty) {
      return '$kind: $message';
    }
    if (message.isNotEmpty) {
      return message;
    }
    if (kind.isNotEmpty) {
      return kind;
    }
  }
  return _string(value);
}

class RuntimeWorkforceConversationLine {
  RuntimeWorkforceConversationLine({required this.role, required this.text});

  factory RuntimeWorkforceConversationLine.fromJson(Map<String, dynamic> json) {
    return RuntimeWorkforceConversationLine(
      role: _string(json['Role'] ?? json['role'], fallback: 'message'),
      text: _string(json['Text'] ?? json['text']),
    );
  }

  final String role;
  final String text;
}

String normalizeWorkforceStatus(String status) {
  return status.trim().toLowerCase().replaceAll('-', '_');
}

bool isActiveWorkforceStatus(String status) {
  switch (normalizeWorkforceStatus(status)) {
    case 'created':
    case 'running':
    case 'working':
    case 'in_progress':
    case 'active':
    case 'queued':
    case 'pending':
    case 'waiting':
      return true;
    default:
      return false;
  }
}

String workforceBehaviorSnapshot(RuntimeWorkforce workforce) {
  for (final team in workforce.teams) {
    final orchestration = team.orchestration;
    if (orchestration.isActive || orchestration.isFailed) {
      final detail = orchestration.displayText;
      if (detail.trim().isEmpty) {
        continue;
      }
      final name = team.displayName.trim();
      if (name.isEmpty) {
        return previewText(detail, max: 96);
      }
      return '${previewText(name, max: 28)}: ${previewText(detail, max: 96)}';
    }
  }
  final agents = <RuntimeWorkforceAgent>[
    for (final team in workforce.teams) ...team.agents,
    ...workforce.agents,
  ];
  if (agents.isEmpty) {
    return '';
  }
  final agent = agents.firstWhere(
    (agent) =>
        isActiveWorkforceStatus(agent.status) ||
        normalizeWorkforceStatus(agent.status) == 'failed',
    orElse: () => agents.first,
  );
  final detail = [
    agent.activity,
    agent.resultSummary,
    if (agent.conversation.isNotEmpty) agent.conversation.last.text,
    agent.error,
    agent.blocker,
  ]
      .map((value) => value.trim().replaceAll(RegExp(r'\s+'), ' '))
      .where((value) => value.isNotEmpty)
      .firstOrNull;
  if (detail == null || detail.isEmpty) {
    return '';
  }
  final name = agent.displayName.trim();
  if (name.isEmpty) {
    return previewText(detail, max: 96);
  }
  return '${previewText(name, max: 28)}: ${previewText(detail, max: 96)}';
}

String workforceCompletionReport(RuntimeWorkforce workforce) {
  final agents = <RuntimeWorkforceAgent>[
    for (final team in workforce.teams) ...team.agents,
    ...workforce.agents,
  ];
  if (agents.isEmpty || workforce.hasActiveAgents) {
    return '';
  }
  final failed = agents
      .where((agent) => normalizeWorkforceStatus(agent.status) == 'failed')
      .toList(growable: false);
  final completed = agents
      .where((agent) => normalizeWorkforceStatus(agent.status) != 'failed')
      .toList(growable: false);
  final buffer = StringBuffer()
    ..writeln()
    ..writeln('## Team agent report')
    ..writeln()
    ..writeln(
      failed.isEmpty
          ? 'All ${agents.length} team agent${agents.length == 1 ? '' : 's'} completed.'
          : '${completed.length}/${agents.length} team agents completed; ${failed.length} failed.',
    );
  for (final team in workforce.teams) {
    final name = team.displayName.trim();
    final status = team.status.trim();
    if (name.isNotEmpty) {
      buffer.writeln('- Team: $name${status.isEmpty ? '' : ' ($status)'}');
    }
    final orchestration = team.orchestration;
    if (!orchestration.isEmpty) {
      buffer.write(
          '- Coordination: ${orchestration.status.isEmpty ? 'unknown' : orchestration.status}');
      final summary = orchestration.resultSummary.trim();
      final fallbackDetail = firstNonEmpty([
        orchestration.error,
        orchestration.activity,
        orchestration.verificationStatus,
      ]).replaceAll(RegExp(r'\s+'), ' ').trim();
      if (summary.isEmpty && fallbackDetail.isNotEmpty) {
        buffer.write(' — $fallbackDetail');
      }
      buffer.writeln();
      if (summary.isNotEmpty) {
        buffer.writeln();
        buffer.writeln(summary);
        buffer.writeln();
      }
    }
  }
  final hasCoordinationSummary = workforce.teams
      .any((team) => team.orchestration.resultSummary.trim().isNotEmpty);
  if (!hasCoordinationSummary) {
    for (final agent in agents) {
      final label =
          agent.displayName.trim().isEmpty ? 'agent' : agent.displayName.trim();
      final status =
          agent.status.trim().isEmpty ? 'unknown' : agent.status.trim();
      final detail = firstNonEmpty([
        agent.resultSummary,
        agent.error,
        agent.blocker,
        if (agent.conversation.isNotEmpty) agent.conversation.last.text,
        agent.activity,
      ]).replaceAll(RegExp(r'\s+'), ' ').trim();
      buffer.write('- $label: $status');
      if (detail.isNotEmpty) {
        buffer.write(' — $detail');
      }
      buffer.writeln();
    }
  }
  return buffer.toString().trimRight();
}

String summarizeToolInput(String raw) {
  final trimmed = raw.trim();
  if (trimmed.isEmpty) {
    return '';
  }
  try {
    final decoded = jsonDecode(trimmed);
    if (decoded is Map) {
      for (final key in [
        'filePath',
        'file_path',
        'path',
        'absolute_path',
        'targetPath',
        'target_path',
        'file',
        'cmd',
        'command',
        'query',
        'url',
        'pattern'
      ]) {
        final value = decoded[key];
        if (value != null && value.toString().trim().isNotEmpty) {
          return value.toString();
        }
      }
    }
  } catch (_) {}
  final compact = trimmed.replaceAll(RegExp(r'\s+'), ' ');
  return compact.length > 96 ? '${compact.substring(0, 96)}...' : compact;
}

String projectNameFromPath(String path, {String fallback = 'Project'}) {
  final parts = path.trim().split(RegExp(r'[/\\]+')).where((p) => p.isNotEmpty);
  return parts.isEmpty ? fallback : parts.last;
}

String normalizeWorkspacePath(String path) {
  final trimmed = path.trim();
  if (trimmed.isEmpty) {
    return '';
  }
  final normalized = trimmed.replaceAll(RegExp(r'[/\\]+$'), '');
  if (normalized.isEmpty && trimmed.startsWith('/')) {
    return '/';
  }
  return normalized;
}

Future<int> archiveLocalProjectChatHistoryFiles({
  required String workspacePath,
  String? chatId,
}) async {
  final workspace = normalizeWorkspacePath(workspacePath);
  if (workspace.isEmpty) {
    return 0;
  }
  final root = io.Directory(joinWorkspacePath(
    workspace,
    const ['.tastecode', 'sessions'],
  ));
  if (!await root.exists()) {
    return 0;
  }
  final archiveRoot = io.Directory(joinWorkspacePath(
    workspace,
    const ['.tastecode', 'archive', 'sessions'],
  ));
  final targetID = chatId?.trim() ?? '';
  var archived = 0;
  try {
    await for (final entity in root.list(recursive: true, followLinks: false)) {
      if (entity is! io.File || !entity.path.endsWith('.jsonl')) {
        continue;
      }
      final sessionID = chatSessionIDFromPath(entity.path);
      if (targetID.isNotEmpty && sessionID != targetID) {
        continue;
      }
      try {
        final target = await localArchiveTargetFile(
          source: entity,
          sessionsRoot: root,
          archiveRoot: archiveRoot,
        );
        await target.parent.create(recursive: true);
        await moveLocalFile(entity, target);
        archived++;
      } catch (_) {
        // Keep archiving other history files even if one entry cannot be moved.
      }
    }
  } on io.FileSystemException {
    // The desktop app may not have OS permission to enumerate a workspace-local
    // .tastecode/sessions directory (for example macOS sandbox/privacy denial).
    // Local archiving is only a compatibility fallback for older runtimes, so do
    // not surface PathAccessException to the chat UI.
    return archived;
  }
  return archived;
}

Future<io.File> localArchiveTargetFile({
  required io.File source,
  required io.Directory sessionsRoot,
  required io.Directory archiveRoot,
}) async {
  final root = normalizeWorkspacePath(sessionsRoot.path);
  final sourcePath = normalizeWorkspacePath(source.path);
  var relative = '${chatSessionIDFromPath(source.path)}.jsonl';
  final prefix = root.endsWith('/') ? root : '$root/';
  if (sourcePath.startsWith(prefix)) {
    relative = sourcePath.substring(prefix.length);
  }
  final segments = relative.split(RegExp(r'[/\\]+')).where((part) {
    return part.trim().isNotEmpty && part != '.' && part != '..';
  }).toList();
  var target = io.File(joinWorkspacePath(archiveRoot.path, segments));
  if (!await target.exists()) {
    return target;
  }
  final ext = RegExp(r'\.[^.]*$').firstMatch(target.path)?.group(0) ?? '';
  final stem = ext.isEmpty
      ? target.path
      : target.path.substring(0, target.path.length - ext.length);
  final stamp = DateTime.now().microsecondsSinceEpoch;
  var index = 0;
  while (true) {
    final suffix = index == 0 ? '$stamp' : '$stamp-$index';
    target = io.File('$stem-$suffix$ext');
    if (!await target.exists()) {
      return target;
    }
    index++;
  }
}

Future<void> moveLocalFile(io.File source, io.File target) async {
  try {
    await source.rename(target.path);
    return;
  } on io.FileSystemException {
    await source.copy(target.path);
    await source.delete();
  }
}

bool isArchiveFallbackError(Object error) {
  if (error is TasteCodeApiException) {
    return error.statusCode == 400 || error.statusCode == 405;
  }
  final text = error.toString().toLowerCase();
  return text.contains('http 400') ||
      text.contains('http 405') ||
      text.contains('method not allowed') ||
      text.contains('action must be');
}

bool isWorkspaceRegistryUnavailable(Object error) {
  if (error is TasteCodeApiException) {
    return error.statusCode == 404 || error.statusCode == 405;
  }
  final text = error.toString().toLowerCase();
  return text.contains('http 404') ||
      text.contains('http 405') ||
      text.contains('404 page not found') ||
      text.contains('method not allowed');
}

String chatSessionIDFromPath(String path) {
  final base = path.trim().split(RegExp(r'[/\\]+')).last;
  final ext = RegExp(r'\.[^.]*$').firstMatch(base)?.group(0) ?? '';
  return ext.isEmpty
      ? base.trim()
      : base.substring(0, base.length - ext.length);
}

String sanitizeTodoStoreSessionID(String sessionID) {
  final safe = sessionID.trim().replaceAll(RegExp(r'[^A-Za-z0-9_.-]'), '_');
  if (safe.isEmpty || safe == '.' || safe == '..') {
    return 'session';
  }
  return safe;
}

String joinWorkspacePath(String base, Iterable<String> parts) {
  var current = normalizeWorkspacePath(base);
  for (final raw in parts) {
    final part = raw.trim();
    if (part.isEmpty) {
      continue;
    }
    if (current.endsWith('/') || current.endsWith('\\')) {
      current = '$current$part';
    } else {
      current = '$current/$part';
    }
  }
  return current;
}

bool sameWorkspacePath(String left, String right) {
  final normalizedLeft = normalizeWorkspacePath(left);
  final normalizedRight = normalizeWorkspacePath(right);
  if (normalizedLeft.isEmpty || normalizedRight.isEmpty) {
    return false;
  }
  if (!kIsWeb && io.Platform.isWindows) {
    return normalizedLeft.toLowerCase() == normalizedRight.toLowerCase();
  }
  return normalizedLeft == normalizedRight;
}

const permissionModeOptions = <String>[
  tcPermissionModeReadOnly,
  tcPermissionModeWorkspaceWrite,
  tcPermissionModeDangerFullAccess,
];

String normalizePermissionMode(String value) {
  final normalized = value.trim().toLowerCase().replaceAll('_', '-');
  switch (normalized) {
    case 'readonly':
    case 'read-only':
    case 'read':
    case 'plan':
      return tcPermissionModeReadOnly;
    case 'workspace-write':
    case 'workspace':
    case 'acceptedits':
    case 'auto':
      return tcPermissionModeWorkspaceWrite;
    case 'danger-full-access':
    case 'full-access':
    case 'full':
    case 'dontask':
      return tcPermissionModeDangerFullAccess;
    default:
      return tcPermissionModeDangerFullAccess;
  }
}

String permissionModeLabel(String mode) {
  switch (normalizePermissionMode(mode)) {
    case tcPermissionModeReadOnly:
      return 'Read only';
    case tcPermissionModeWorkspaceWrite:
      return 'Workspace write';
    case tcPermissionModeDangerFullAccess:
      return 'Full access';
    default:
      return 'Full access';
  }
}

String permissionModeDescription(String mode) {
  switch (normalizePermissionMode(mode)) {
    case tcPermissionModeReadOnly:
      return 'Inspect files and ask before making changes.';
    case tcPermissionModeWorkspaceWrite:
      return 'Edit files inside the active workspace.';
    case tcPermissionModeDangerFullAccess:
      return 'Run unrestricted tools after macOS allows disk access.';
    default:
      return 'Run unrestricted tools after macOS allows disk access.';
  }
}

IconData permissionModeIcon(String mode) {
  switch (normalizePermissionMode(mode)) {
    case tcPermissionModeReadOnly:
      return Icons.visibility_outlined;
    case tcPermissionModeWorkspaceWrite:
      return Icons.edit_note_outlined;
    case tcPermissionModeDangerFullAccess:
      return Icons.security;
    default:
      return Icons.security;
  }
}

Color permissionModeColor(String mode) {
  switch (normalizePermissionMode(mode)) {
    case tcPermissionModeReadOnly:
      return tcBlue;
    case tcPermissionModeWorkspaceWrite:
      return tcGreen;
    case tcPermissionModeDangerFullAccess:
      return tcYellow;
    default:
      return tcYellow;
  }
}

Map<String, dynamic> _jsonMap(Object? value) {
  if (value is Map<String, dynamic>) {
    return value;
  }
  if (value is Map) {
    return value.map((key, item) => MapEntry(key.toString(), item));
  }
  return <String, dynamic>{};
}

Map<String, String> _stringMap(Object? value) {
  final map = _jsonMap(value);
  return {
    for (final entry in map.entries)
      if (entry.value != null && entry.value.toString().trim().isNotEmpty)
        entry.key: entry.value.toString(),
  };
}

List<Object?> _list(Object? value) {
  if (value is List) {
    return value;
  }
  return const [];
}

List<String> _stringList(Object? value) {
  return _list(value).map((item) => item.toString()).toList();
}

List<String> _askOptionList(Map<String, dynamic> json) {
  final raw = _list(json['options']).isNotEmpty
      ? _list(json['options'])
      : _list(json['choices']);
  final options = <String>[];
  final seen = <String>{};
  for (final item in raw) {
    final option = _askOptionText(item);
    if (option.isEmpty || seen.contains(option)) {
      continue;
    }
    seen.add(option);
    options.add(option);
  }
  return options;
}

String _askOptionText(Object? value) {
  if (value is Map) {
    final map = _jsonMap(value);
    final label = _string(
      map['label'] ??
          map['title'] ??
          map['text'] ??
          map['value'] ??
          map['name'] ??
          map['id'],
    ).trim();
    final description = _string(
      map['description'] ?? map['summary'] ?? map['subtitle'],
    ).trim();
    if (label.isEmpty) {
      return description;
    }
    if (description.isEmpty || description == label) {
      return label;
    }
    return '$label - $description';
  }
  return _string(value).trim();
}

Color logLevelColor(String level) {
  final normalized = level.trim().toLowerCase();
  if (normalized.contains('error') || normalized == 'err') {
    return tcRed;
  }
  if (normalized.contains('warn')) {
    return tcYellow;
  }
  if (normalized.contains('debug') || normalized.contains('trace')) {
    return tcBlue;
  }
  return tcGreen;
}

bool isDeveloperLogsEndpointUnavailable(String error) {
  final normalized = error.toLowerCase();
  return normalized.contains('developer log endpoint') ||
      normalized.contains('http 404') ||
      normalized.contains('404 page not found');
}

String compactLogTimestamp(String value) {
  final parsed = DateTime.tryParse(value);
  if (parsed == null) {
    return value;
  }
  final local = parsed.toLocal();
  return '${local.hour.toString().padLeft(2, '0')}:'
      '${local.minute.toString().padLeft(2, '0')}:'
      '${local.second.toString().padLeft(2, '0')}';
}

String _string(Object? value, {String fallback = ''}) {
  if (value == null) {
    return fallback;
  }
  final text = value.toString();
  return text.isEmpty ? fallback : text;
}

int _int(Object? value, {int fallback = 0}) {
  if (value is int) {
    return value;
  }
  if (value is num) {
    return value.toInt();
  }
  return int.tryParse(value?.toString() ?? '') ?? fallback;
}

DateTime _dateTime(Object? value, {DateTime? fallback}) {
  if (value is DateTime) {
    return value;
  }
  if (value is int) {
    return DateTime.fromMillisecondsSinceEpoch(value);
  }
  if (value is num) {
    return DateTime.fromMillisecondsSinceEpoch(value.toInt());
  }
  final text = value?.toString().trim() ?? '';
  if (text.isNotEmpty) {
    final parsed = DateTime.tryParse(text);
    if (parsed != null) {
      return parsed;
    }
    final millis = int.tryParse(text);
    if (millis != null) {
      return DateTime.fromMillisecondsSinceEpoch(millis);
    }
  }
  return fallback ?? DateTime.fromMillisecondsSinceEpoch(0);
}

double _double(Object? value) {
  if (value is double) {
    return value;
  }
  if (value is num) {
    return value.toDouble();
  }
  return double.tryParse(value?.toString() ?? '') ?? 0;
}

bool _bool(Object? value, {bool fallback = false}) {
  if (value is bool) {
    return value;
  }
  if (value == null) {
    return fallback;
  }
  final text = value.toString().toLowerCase();
  if (text.isEmpty) {
    return fallback;
  }
  return text == 'true' || text == '1' || text == 'yes';
}

String _basename(String path) {
  final parts = path.split(RegExp(r'[/\\]+'));
  return parts.isEmpty ? path : parts.last;
}

String _countLabel(int count, String singular, String plural) {
  return count == 1 ? '1 $singular' : '$count $plural';
}

Map<String, dynamic> _decodeToolMap(String raw) {
  final trimmed = raw.trim();
  if (trimmed.isEmpty) {
    return <String, dynamic>{};
  }
  try {
    return _jsonMap(jsonDecode(trimmed));
  } catch (_) {
    return <String, dynamic>{};
  }
}

bool _bashOutputLooksFailedDespiteLegacyTimeout(
  Map<String, dynamic> outputMap,
) {
  if (!_bool(outputMap['interrupted'])) {
    return false;
  }
  final reason = _string(outputMap['returnCodeInterpretation'],
          fallback: _string(outputMap['return_code_interpretation']))
      .trim()
      .toLowerCase();
  if (!_isLegacyTimeoutReason(reason)) {
    return false;
  }
  return _toolFailureEvidenceTextLooksLikeFailure(
    _toolFailureEvidenceText(outputMap),
  );
}

bool _isLegacyTimeoutReason(String reason) {
  return reason == 'timeout' ||
      reason == 'idle_timeout' ||
      reason == 'idle timeout';
}

String _toolFailureEvidenceText(Map<String, dynamic> outputMap) {
  return [
    _string(outputMap['stdout']),
    _nonLegacyTimeoutStderrLines(_string(outputMap['stderr'])).join('\n'),
    _string(outputMap['error']),
    _string(outputMap['message']),
    _string(outputMap['detail']),
  ].where((item) => item.trim().isNotEmpty).join('\n');
}

List<String> _nonLegacyTimeoutStderrLines(String stderr) {
  final lines = stderr
      .split('\n')
      .map((line) => line.trimRight())
      .where((line) => line.trim().isNotEmpty)
      .toList();
  return [
    for (final line in lines)
      if (!_isLegacyTimeoutMarker(line)) line,
  ];
}

bool _isLegacyTimeoutMarker(String text) {
  final lower = text.trim().toLowerCase();
  return lower == 'command interrupted: timeout' ||
      lower == 'command interrupted: idle_timeout' ||
      lower == 'command interrupted: idle timeout' ||
      lower == 'command exceeded timeout' ||
      lower.startsWith('command exceeded timeout of ');
}

bool _toolFailureEvidenceTextLooksLikeFailure(String text) {
  final lower = text.toLowerCase();
  if (lower.trim().isEmpty) {
    return false;
  }
  return lower.contains('traceback (most recent call last)') ||
      lower.contains('filenotfounderror') ||
      lower.contains('modulenotfounderror') ||
      lower.contains('permissionerror') ||
      lower.contains('syntaxerror') ||
      lower.contains('systemexit') ||
      lower.contains('target block not found') ||
      lower.contains('no such file or directory') ||
      lower.contains('file not found');
}
