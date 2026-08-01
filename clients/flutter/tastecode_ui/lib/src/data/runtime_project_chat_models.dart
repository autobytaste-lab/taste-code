// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of 'runtime_models.dart';

class ProjectChatConversation {
  ProjectChatConversation({
    required String chatId,
    String? sessionGroupId,
    required this.title,
    required List<ProjectChatMessage> messages,
    this.activeSkills = const [],
    this.modelRoute = ChatModelRoute.empty,
    this.loadedThrough = '',
    this.loadedThroughSeq = 0,
    this.running = false,
    this.activeTurnStartSeq = 0,
    this.activeTurnLastSeq = 0,
    this.displayWindowFrom = 0,
    this.displayWindowTo = 0,
    this.totalMessages = 0,
    this.hasMoreBefore = false,
  })  : chatId = canonicalChatHistoryId(chatId),
        sessionGroupId = canonicalChatHistoryId(
          sessionGroupId?.trim().isNotEmpty == true ? sessionGroupId! : chatId,
        ),
        messages = orderProjectChatMessagesForDisplay(messages);

  factory ProjectChatConversation.fromJson(Map<String, dynamic> json) {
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
    final messages = _list(json['messages'])
        .map((item) => ProjectChatMessage.fromJson(_jsonMap(item)))
        .where((message) =>
            message.hasDisplayContent ||
            _projectMessageHasStructuredToolActivity(message))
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
      sessionGroupId: sessionGroupId,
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
      running: _bool(json['running']),
      activeTurnStartSeq: _int(
        json['activeTurnStartSeq'] ?? json['active_turn_start_seq'],
      ),
      activeTurnLastSeq: _int(
        json['activeTurnLastSeq'] ?? json['active_turn_last_seq'],
      ),
      displayWindowFrom:
          _int(json['displayWindowFrom'] ?? json['display_window_from']),
      displayWindowTo: _int(
        json['displayWindowTo'] ?? json['display_window_to'],
        fallback: messages.length,
      ),
      totalMessages: _int(
        json['totalMessages'] ?? json['total_messages'] ?? json['messageCount'],
        fallback: messages.length,
      ),
      hasMoreBefore: _bool(json['hasMoreBefore'] ?? json['has_more_before']),
    );
  }

  final String chatId;
  final String sessionGroupId;
  final String title;
  final List<ProjectChatMessage> messages;
  final List<ActiveSkillRef> activeSkills;
  final ChatModelRoute modelRoute;
  final String loadedThrough;
  final int loadedThroughSeq;
  final bool running;
  final int activeTurnStartSeq;
  final int activeTurnLastSeq;

  bool get hasActiveTurnBoundary => activeTurnStartSeq > 0;

  bool isSeqInsideActiveTurn(int seq) {
    if (seq <= 0 || activeTurnStartSeq <= 0) {
      return false;
    }
    final last = activeTurnLastSeq;
    if (last <= 0) {
      return seq >= activeTurnStartSeq;
    }
    return seq >= activeTurnStartSeq && seq <= last;
  }

  bool get isHydratedThroughActiveTurn {
    if (!hasActiveTurnBoundary || activeTurnLastSeq <= 0) {
      return false;
    }
    return loadedThroughSeq >= activeTurnLastSeq;
  }

  final int displayWindowFrom;
  final int displayWindowTo;
  final int totalMessages;
  final bool hasMoreBefore;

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
    var autobytasteBootstrapped = false;
    final displayMode = _conversationDisplayModeForRoute(modelRoute);
    var index = 0;
    while (index < messages.length) {
      final message = messages[index];
      if (_isRedundantWorkedStatusAssistantMessage(message)) {
        index++;
        continue;
      }
      if (message.role.trim().toLowerCase() == 'assistant' &&
          _shouldCoalesceLoadedAssistantTurnAt(messages, index)) {
        final merged = _coalescedLoadedAssistantTurn(
          messages,
          index,
          fallbackDisplayMode: displayMode,
        );
        chat.messages.add(merged.message);
        index = merged.nextIndex;
        continue;
      }
      final chatMessage = message.toChatMessage(
        fallbackDisplayMode: displayMode,
      );
      chat.messages.add(chatMessage);
      if (_messageBootstrapsAutoByTaste(message)) {
        autobytasteBootstrapped = true;
      }
      index++;
    }
    normalizeChatMessagesForStableDisplay(chat.messages);
    assert(() {
      final summary = chatMessageOrderSummary(chat.messages);
      if (!summary.inDisplayOrder) {
        debugPrint(
          '[TasteCode ChatOrder] ProjectChatConversation.toChatConversation '
          'chat=$chatId $summary',
        );
      }
      return true;
    }());
    chat.AutoByTasteBootstrapped = autobytasteBootstrapped;
    chat.hasMoreBefore = hasMoreBefore;
    chat.totalBackendMessages = totalMessages;
    chat.loadedThroughSeq = loadedThroughSeq;
    chat.runningFromBackend = running;
    chat.activeTurnStartSeq = activeTurnStartSeq;
    chat.activeTurnLastSeq = activeTurnLastSeq;
    return chat;
  }
}

class _CoalescedLoadedAssistantTurn {
  const _CoalescedLoadedAssistantTurn({
    required this.message,
    required this.nextIndex,
  });

  final ChatMessage message;
  final int nextIndex;
}

bool _shouldCoalesceLoadedAssistantTurnAt(
  List<ProjectChatMessage> messages,
  int index,
) {
  final message = messages[index];
  if (message.role.trim().toLowerCase() != 'assistant') {
    return false;
  }
  if (_projectMessageHasStructuredToolActivity(message)) {
    return true;
  }
  if (index + 1 >= messages.length) {
    return false;
  }
  final next = messages[index + 1];
  return next.role.trim().toLowerCase() == 'assistant' &&
      message.seq > 0 &&
      next.seq == message.seq &&
      _projectMessageHasStructuredToolActivity(next);
}

_CoalescedLoadedAssistantTurn _coalescedLoadedAssistantTurn(
  List<ProjectChatMessage> messages,
  int startIndex, {
  required ConversationDisplayMode fallbackDisplayMode,
}) {
  final first = messages[startIndex].toChatMessage(
    fallbackDisplayMode: fallbackDisplayMode,
  );
  var index = startIndex + 1;
  while (index < messages.length) {
    final next = messages[index];
    if (next.role.trim().toLowerCase() != 'assistant') {
      break;
    }
    if (!_projectMessageHasStructuredToolActivity(next)) {
      if (next.text.trim().isNotEmpty || next.reasoningText.trim().isNotEmpty) {
        first.text = next.text;
        if (next.reasoningText.trim().isNotEmpty) {
          first.appendReasoning(next.reasoningText);
        }
        first.completedAt = next.createdAt;
        index++;
      }
      break;
    }
    final activity = next.toChatMessage(
      fallbackDisplayMode: fallbackDisplayMode,
    );
    _appendLoadedAssistantActivity(first, activity);
    first.completedAt = activity.completedAt ?? next.createdAt;
    index++;
  }
  return _CoalescedLoadedAssistantTurn(message: first, nextIndex: index);
}

void _appendLoadedAssistantActivity(
  ChatMessage target,
  ChatMessage activity,
) {
  for (final element in activity.elements) {
    switch (element.kind) {
      case ConversationElementKind.text:
        target.appendText(element.text, startedAt: element.startedAt);
        break;
      case ConversationElementKind.reasoning:
        _appendLoadedReasoningElement(target, element);
        break;
      case ConversationElementKind.tool:
        final tool = element.tool;
        if (tool != null) {
          _addLoadedHistoryToolElement(
            target,
            tool,
            startedAt: element.startedAt,
            completedAt: element.completedAt,
          );
        }
        break;
      case ConversationElementKind.ask:
        final ask = element.ask;
        if (ask != null) {
          target.appendAsk(ask);
        }
        break;
      case ConversationElementKind.steerPrompt:
        break;
    }
  }
  final elementToolKeys = activity.elements
      .where((element) => element.kind == ConversationElementKind.tool)
      .map((element) => element.tool)
      .whereType<RuntimeTool>()
      .map((tool) => tool.key)
      .where((key) => key.trim().isNotEmpty)
      .toSet();
  for (final tool in activity.tools.values.toList()) {
    if (!elementToolKeys.contains(tool.key)) {
      target.upsertTool(tool);
    }
  }
  if (activity.text.trim().isNotEmpty &&
      (target.text.trim().isEmpty ||
          !_loadedAssistantElementsTextEquals(
              activity.text, target.elements))) {
    target.text = activity.text;
  }
  if (activity.reasoningText.trim().isNotEmpty &&
      target.reasoningText.trim().isEmpty) {
    target.appendReasoning(activity.reasoningText);
  }
}

ConversationDisplayMode _conversationDisplayModeForRoute(ChatModelRoute route) {
  if (route.isVllmProviderRoute) {
    return ConversationDisplayMode.vllm;
  }
  // Historical/project chat turns are rendered with the same provider-independent
  // conversation contract as live turns. Provider-specific stream normalization
  // happens before elements reach the UI.
  return ConversationDisplayMode.codex;
}

bool _messageBootstrapsAutoByTaste(ProjectChatMessage message) {
  if (message.role.trim().toLowerCase() != 'user') {
    return false;
  }
  final text = message.text.trim();
  return isAutoByTastelashPrompt(text) || text.startsWith('AutoByTaste: "');
}

bool _isRedundantWorkedStatusAssistantMessage(ProjectChatMessage message) {
  if (message.role.trim().toLowerCase() != 'assistant') {
    return false;
  }
  if (message.reasoningText.trim().isNotEmpty ||
      message.elements.isNotEmpty ||
      message.tools.isNotEmpty ||
      message.attachments.isNotEmpty) {
    return false;
  }
  return _shouldSuppressDisplayStateActivityStatus(message.text);
}

List<ProjectChatMessage> orderProjectChatMessagesForDisplay(
  Iterable<ProjectChatMessage> messages,
) {
  final materialized = messages.toList();
  final allSequenced = materialized.isNotEmpty &&
      materialized.every((message) => message.seq > 0);
  final indexed = materialized
      .asMap()
      .entries
      .map((entry) => (index: entry.key, message: entry.value))
      .toList();
  indexed.sort((a, b) {
    final left = a.message;
    final right = b.message;
    if (allSequenced) {
      // Order chronologically by the authoritative createdAt first (the actual
      // message chronology), with seq as the deterministic tie-breaker. This
      // keeps a user prompt sent before its assistant reply from rendering below
      // it even when seq reflects append/write order that disagrees with the
      // visible timeline.
      if (left.hasChronologyTimestamp &&
          right.hasChronologyTimestamp &&
          left.createdAt != right.createdAt) {
        return left.createdAt.compareTo(right.createdAt);
      }
      final bySeq = left.seq.compareTo(right.seq);
      if (bySeq != 0) {
        return bySeq;
      }
      // Duplicate seqs can occur for rows that belong to the same logical turn
      // (for example assistant activity rows plus the final response) and also
      // at the boundary between turns in a single long-running chat session.
      // Preserve backend array order for equal seq rows: role-based reordering
      // can move a later user prompt above the previous assistant final/activity
      // row, which makes the Worked tab attach compacted assistant activity to
      // the wrong task.
      return a.index.compareTo(b.index);
    }
    // Prefer the message/activity creation time as the visible chronology for
    // legacy or partially sequenced history only when both rows carry real
    // backend chronology timestamps. Rows parsed without timestamps use a local
    // DateTime.now() fallback; sorting by those synthetic values makes display
    // order depend on parse timing instead of the saved transcript order.
    final canSortByCreatedAt =
        left.hasChronologyTimestamp && right.hasChronologyTimestamp ||
            _canRepairLegacyAssistantBeforeUserTimestampOrder(a, b);
    if (canSortByCreatedAt) {
      final byCreatedAt = left.createdAt.compareTo(right.createdAt);
      if (byCreatedAt != 0) {
        return byCreatedAt;
      }
    }
    if (left.seq > 0 && right.seq > 0) {
      final bySeq = left.seq.compareTo(right.seq);
      if (bySeq != 0) {
        return bySeq;
      }
      return a.index.compareTo(b.index);
    }
    return a.index.compareTo(b.index);
  });
  return List<ProjectChatMessage>.unmodifiable(
    indexed.map((entry) => entry.message),
  );
}

int _sameSequencedTurnRoleOrder(
  ProjectChatMessage left,
  ProjectChatMessage right,
) {
  if (left.seq <= 0 || right.seq <= 0 || left.seq != right.seq) {
    return 0;
  }
  final leftRole = left.role.trim().toLowerCase();
  final rightRole = right.role.trim().toLowerCase();
  if (leftRole == rightRole) {
    return 0;
  }
  if (leftRole == 'user') {
    return -1;
  }
  if (rightRole == 'user') {
    return 1;
  }
  return 0;
}

bool _canRepairLegacyAssistantBeforeUserTimestampOrder(
  ({int index, ProjectChatMessage message}) a,
  ({int index, ProjectChatMessage message}) b,
) {
  final leftRole = a.message.role.trim().toLowerCase();
  final rightRole = b.message.role.trim().toLowerCase();
  if (leftRole == rightRole) {
    return false;
  }
  final assistant = leftRole == 'assistant' ? a : b;
  final user = leftRole == 'user' ? a : b;
  // Generic user row timestamps can be row-write times, so don't let them
  // reorder already user-first transcripts. They are still useful to repair
  // legacy rows persisted assistant/activity first and user second.
  return assistant.index < user.index &&
      assistant.message.hasChronologyTimestamp &&
      user.message.createdAt.isBefore(assistant.message.createdAt);
}

DateTime? _projectChatMessageCreatedAt(Map<String, dynamic> json) {
  final role =
      _string(json['role'], fallback: 'assistant').trim().toLowerCase();
  // Persisted user prompt rows can carry both a storage row timestamp
  // (`createdAt`/`timestamp`) and the actual prompt timestamp. The row timestamp
  // is often written after the assistant response is materialized, so using it
  // makes loaded history render as assistant -> user. Prefer the prompt-specific
  // aliases for user messages; keep generic createdAt handling for assistant
  // rows and legacy payloads without prompt metadata.
  if (role == 'user') {
    final promptCreatedAt = _projectChatUserPromptCreatedAt(json);
    if (promptCreatedAt != null) {
      return promptCreatedAt;
    }
  }
  return _jsonCreatedAt(json) ?? _projectMessageActivityStartedAt(json);
}

DateTime? _projectChatUserPromptCreatedAt(Map<String, dynamic> json) {
  return _nullableDateTime(
    json['promptCreatedAt'] ??
        json['prompt_created_at'] ??
        json['promptCreatedAtMs'] ??
        json['prompt_created_at_ms'] ??
        json['userPromptCreatedAt'] ??
        json['user_prompt_created_at'] ??
        json['userPromptCreatedAtMs'] ??
        json['user_prompt_created_at_ms'],
  );
}

bool _projectChatMessageHasAuthoritativeChronologyTimestamp(
  Map<String, dynamic> json,
  DateTime? createdAt,
) {
  if (createdAt == null) {
    return false;
  }
  final role =
      _string(json['role'], fallback: 'assistant').trim().toLowerCase();
  if (role == 'user') {
    // For user rows, generic createdAt/timestamp may be the persistence row write
    // time, not the actual prompt time. Only prompt-specific aliases or ordered
    // user elements are safe to use as chronology metadata.
    return _projectChatUserPromptCreatedAt(json) != null ||
        _projectMessageActivityStartedAt(json) != null;
  }
  return true;
}

String _projectChatMessageText(Map<String, dynamic> json) {
  final explicitText = _string(json['text']);
  if (explicitText.isNotEmpty) {
    return explicitText;
  }

  final role =
      _string(json['role'], fallback: 'assistant').trim().toLowerCase();
  final value = role == 'user'
      ? json['content'] ??
          json['prompt'] ??
          json['userPrompt'] ??
          json['user_prompt'] ??
          json['displayText'] ??
          json['display_text'] ??
          json['displayPrompt'] ??
          json['display_prompt'] ??
          json['inputText'] ??
          json['input_text'] ??
          json['request'] ??
          json['query'] ??
          json['message'] ??
          json['input']
      : json['content'] ??
          json['message'] ??
          json['assistantText'] ??
          json['assistant_text'] ??
          json['displayText'] ??
          json['display_text'] ??
          json['response'] ??
          json['output'];
  return _string(value);
}

DateTime? _projectMessageActivityStartedAt(Map<String, dynamic> json) {
  DateTime? earliest;
  void remember(DateTime? value) {
    if (value == null) {
      return;
    }
    if (earliest == null || value.isBefore(earliest!)) {
      earliest = value;
    }
  }

  for (final item in _list(json['elements'])) {
    final elementJson = _jsonMap(item);
    if (elementJson.isEmpty) {
      continue;
    }
    remember(_jsonCreatedAt(elementJson));
    final toolJson = _jsonMap(elementJson['tool']);
    if (toolJson.isNotEmpty) {
      remember(_jsonCreatedAt(toolJson));
    }
  }
  for (final item in _list(json['tools'])) {
    remember(_jsonCreatedAt(_jsonMap(item)));
  }
  return earliest;
}

class ProjectChatMessage {
  ProjectChatMessage({
    required this.role,
    required this.text,
    this.reasoningText = '',
    List<ConversationElement> elements = const [],
    List<RuntimeTool> tools = const [],
    this.conversationDisplayMode = ConversationDisplayMode.auto,
    this.turnSummary,
    DateTime? createdAt,
    bool? hasChronologyTimestamp,
    List<ChatAttachment> attachments = const [],
    this.id = '',
    this.seq = 0,
  })  : createdAt = createdAt ?? DateTime.now(),
        hasChronologyTimestamp = hasChronologyTimestamp ?? createdAt != null,
        elements = List<ConversationElement>.unmodifiable(elements),
        tools = List<RuntimeTool>.unmodifiable(tools),
        attachments = List<ChatAttachment>.unmodifiable(attachments);

  factory ProjectChatMessage.fromJson(Map<String, dynamic> json) {
    final mode = normalizeConversationDisplayMode(
      _string(json['conversationDisplayMode'] ??
          json['conversation_display_mode'] ??
          json['displayMode'] ??
          json['display_mode']),
    );
    final createdAt = _projectChatMessageCreatedAt(json);
    return ProjectChatMessage(
      role: _string(json['role'], fallback: 'assistant'),
      text: _projectChatMessageText(json),
      reasoningText: _string(json['reasoning'] ?? json['reasoningText']),
      elements: _list(json['elements'])
          .map((item) => _projectConversationElementFromJson(_jsonMap(item)))
          .whereType<ConversationElement>()
          .toList(),
      tools: _list(json['tools'])
          .map((item) => RuntimeTool.fromJson(_jsonMap(item)))
          .toList(),
      conversationDisplayMode: mode,
      turnSummary: parseTurnSummaryPayload(json),
      createdAt: createdAt,
      hasChronologyTimestamp:
          _projectChatMessageHasAuthoritativeChronologyTimestamp(
        json,
        createdAt,
      ),
      attachments: _list(json['attachments'])
          .map((item) => ChatAttachment.fromJson(_jsonMap(item)))
          .where((attachment) =>
              attachment.isPlugin || attachment.path.trim().isNotEmpty)
          .toList(),
      id: _string(json['id']),
      seq: _int(json['seq']),
    );
  }

  final String role;
  final String text;
  final String reasoningText;
  final List<ConversationElement> elements;
  final List<RuntimeTool> tools;
  final ConversationDisplayMode conversationDisplayMode;
  final TurnToolSummary? turnSummary;
  final DateTime createdAt;

  /// True when [createdAt] came from backend chronology data (message timestamp,
  /// prompt timestamp, element/tool timestamp, etc.). False when it is only the
  /// constructor's local fallback. Synthetic fallback times must not drive
  /// history sorting because they depend on parse timing and can make the same
  /// saved chat render in a different order across hydrations.
  final bool hasChronologyTimestamp;

  final List<ChatAttachment> attachments;

  /// Stable backend-assigned message id (e.g. "msg-..."). Empty for legacy
  /// sessions that predate the id field.
  final String id;

  /// Backend-assigned monotonic sequence number used for display ordering.
  /// Zero for legacy messages; falls back to insertion order in that case.
  final int seq;

  bool get hasDisplayContent =>
      text.trim().isNotEmpty ||
      reasoningText.trim().isNotEmpty ||
      elements.isNotEmpty ||
      tools.isNotEmpty ||
      turnSummary?.hasChanges == true ||
      attachments.isNotEmpty;

  ChatMessage toChatMessage({
    ConversationDisplayMode fallbackDisplayMode = ConversationDisplayMode.codex,
  }) {
    if (role.trim().toLowerCase() == 'user') {
      final user = ChatMessage.user(
        chatEndUserDisplayText(text),
        startedAt: createdAt,
        attachments: attachments,
        id: id,
        seq: seq,
        hasChronologyTimestamp: hasChronologyTimestamp,
      );
      for (final element in elements) {
        if (element.kind == ConversationElementKind.steerPrompt) {
          if (!chatTextIsHiddenAttachedContextPrompt(element.text)) {
            user.appendSteerPrompt(element.text);
          }
        } else if (element.kind == ConversationElementKind.text &&
            element.text.trim().isNotEmpty &&
            user.text.trim().isEmpty) {
          final displayText = chatEndUserDisplayText(element.text);
          if (displayText.trim().isNotEmpty) {
            user.appendText(displayText, startedAt: element.startedAt);
          }
        }
      }
      return user;
    }
    final rawDisplayMode =
        conversationDisplayMode == ConversationDisplayMode.auto
            ? fallbackDisplayMode
            : conversationDisplayMode;
    final displayMode =
        rawDisplayMode == ConversationDisplayMode.vllm && elements.isNotEmpty
            ? ConversationDisplayMode.codex
            : rawDisplayMode;
    final renderReasoningTextAsRaw =
        rawDisplayMode == ConversationDisplayMode.vllm;
    final displayText =
        _shouldSuppressLoadedAssistantToolPayloadText(this) ? '' : text;
    if (elements.isEmpty) {
      final assistant = ChatMessage.assistant(
        displayText,
        startedAt: createdAt,
        reasoningText: reasoningText,
        conversationDisplayMode: displayMode,
        renderReasoningTextAsRaw: renderReasoningTextAsRaw,
        id: id,
        seq: seq,
        hasChronologyTimestamp: hasChronologyTimestamp,
      );
      for (final tool in tools) {
        assistant.upsertTool(tool);
      }
      assistant.turnSummary = turnSummary;
      if (assistant.turnDone) {
        assistant.markTurnDone();
      }
      return assistant;
    }
    final assistant = ChatMessage.assistant(
      '',
      startedAt: createdAt,
      conversationDisplayMode: displayMode,
      renderReasoningTextAsRaw: renderReasoningTextAsRaw,
      id: id,
      seq: seq,
      hasChronologyTimestamp: hasChronologyTimestamp,
    );
    for (final element in elements) {
      switch (element.kind) {
        case ConversationElementKind.text:
          assistant.appendText(element.text, startedAt: element.startedAt);
          break;
        case ConversationElementKind.reasoning:
          _appendLoadedReasoningElement(assistant, element);
          break;
        case ConversationElementKind.tool:
          final tool = _projectRuntimeToolForElement(element.tool, tools);
          if (tool != null) {
            _addLoadedHistoryToolElement(
              assistant,
              tool,
              startedAt: element.startedAt,
              completedAt: element.completedAt,
            );
          }
          break;
        case ConversationElementKind.steerPrompt:
          break;
        case ConversationElementKind.ask:
          final ask = element.ask;
          if (ask != null) {
            assistant.appendAsk(ask);
          }
          break;
      }
    }
    if (displayText.trim().isNotEmpty) {
      // Loaded history can carry the same assistant text twice: once as the
      // canonical aggregate `text` and again as one or more text elements from
      // the persisted stream transcript. After a web reconnect that made the UI
      // render duplicate answer content (aggregate text plus identical element
      // text). Keep the ordered element transcript as the visible display source
      // when it already represents the aggregate text exactly; otherwise keep
      // `message.text` as the final/copy/title value for tool-interleaved turns.
      if (!_loadedAssistantElementsTextEquals(
          displayText, assistant.elements)) {
        assistant.text = displayText;
      }
    }
    if (assistant.text.trim().isEmpty &&
        displayText.trim().isNotEmpty &&
        !_loadedAssistantElementsTextEquals(displayText, assistant.elements)) {
      assistant.insertTextBeforeToolsWhenEmpty(displayText);
    }
    if (assistant.reasoningText.trim().isEmpty &&
        reasoningText.trim().isNotEmpty) {
      assistant.appendReasoning(reasoningText);
    }
    final elementToolKeys = elements
        .where((element) => element.kind == ConversationElementKind.tool)
        .map((element) => element.tool)
        .whereType<RuntimeTool>()
        .map((tool) => tool.key)
        .where((key) => key.trim().isNotEmpty)
        .toSet();
    for (final tool in tools) {
      if (elementToolKeys.contains(tool.key)) {
        continue;
      }
      assistant.upsertTool(tool);
    }
    assistant.turnSummary = turnSummary;
    if (assistant.turnDone) {
      assistant.markTurnDone();
    }
    return assistant;
  }
}

RuntimeTool? _projectRuntimeToolForElement(
  RuntimeTool? elementTool,
  List<RuntimeTool> tools,
) {
  if (elementTool == null) {
    return null;
  }
  if (tools.isEmpty) {
    return elementTool;
  }
  final elementKey = elementTool.key.trim();
  if (elementKey.isNotEmpty) {
    for (final tool in tools) {
      if (tool.key.trim() == elementKey) {
        return tool;
      }
    }
  }
  final elementId = elementTool.id.trim();
  if (elementId.isNotEmpty) {
    for (final tool in tools) {
      if (tool.id.trim() == elementId) {
        return tool;
      }
    }
  }
  final elementName = elementTool.name.trim();
  if (elementName.isNotEmpty) {
    for (final tool in tools) {
      if (tool.name.trim() == elementName) {
        return tool;
      }
    }
  }
  return elementTool;
}

void _addLoadedHistoryToolElement(
  ChatMessage assistant,
  RuntimeTool tool, {
  DateTime? startedAt,
  DateTime? completedAt,
}) {
  final key = tool.key.trim();
  if (key.isEmpty) {
    assistant.upsertTool(tool, receivedAt: startedAt ?? tool.createdAt);
    return;
  }
  if (assistant.tools.containsKey(key)) {
    assistant.upsertTool(tool, receivedAt: startedAt ?? tool.createdAt);
    return;
  }
  assistant.tools[key] = tool;
  assistant.elements.add(
    ConversationElement.tool(
      tool,
      startedAt: startedAt ?? tool.createdAt,
    )..completedAt = completedAt,
  );
}

void _appendLoadedReasoningElement(
  ChatMessage assistant,
  ConversationElement element,
) {
  final value = element.text;
  if (value.trim().isEmpty) {
    return;
  }
  assistant.appendReasoning(value);
  final last = assistant.elements.isEmpty ? null : assistant.elements.last;
  if (last != null &&
      last.kind == ConversationElementKind.reasoning &&
      last.startedAt != element.startedAt) {
    assistant.elements[assistant.elements.length - 1] =
        ConversationElement.reasoning(
      last.text,
      startedAt: element.startedAt,
    )..completedAt = last.completedAt;
  }
}

bool _loadedAssistantElementsTextEquals(
  String text,
  List<ConversationElement> elements,
) {
  final normalizedText = _normalizedLoadedAssistantText(text);
  if (normalizedText.isEmpty) {
    return false;
  }
  final elementText = elements
      .where((element) => element.kind == ConversationElementKind.text)
      .map((element) => element.text.trim())
      .where((value) => value.isNotEmpty)
      .join('\n');
  return _normalizedLoadedAssistantText(elementText) == normalizedText;
}

String _normalizedLoadedAssistantText(String text) {
  return text.trim().replaceAll(RegExp(r'\s+'), ' ');
}

bool _shouldSuppressLoadedAssistantToolPayloadText(ProjectChatMessage message) {
  if (message.role.trim().toLowerCase() != 'assistant') {
    return false;
  }
  if (!_projectMessageHasStructuredToolActivity(message)) {
    return false;
  }
  return _looksLikeStandaloneLoadedToolPayloadText(message.text);
}

bool _projectMessageHasStructuredToolActivity(ProjectChatMessage message) {
  return message.tools.isNotEmpty ||
      message.elements.any(
        (element) => element.kind == ConversationElementKind.tool,
      );
}

bool _looksLikeStandaloneLoadedToolPayloadText(String text) {
  final trimmed = text.trim();
  if (trimmed.isEmpty) {
    return false;
  }
  if (_looksLikeStandaloneXmlToolPayloadText(trimmed)) {
    return true;
  }
  if (!_looksLikeCompleteJsonContainer(trimmed)) {
    return false;
  }
  try {
    return _decodedJsonLooksLikeToolPayload(jsonDecode(trimmed));
  } catch (_) {
    return false;
  }
}

bool _looksLikeStandaloneXmlToolPayloadText(String trimmed) {
  final lower = trimmed.toLowerCase();
  if (lower.startsWith('<tool_call') || lower.startsWith('<function=')) {
    return true;
  }
  if (lower.startsWith('<arguments>')) {
    return true;
  }
  return lower.startsWith('<name>') && lower.contains('<arguments>');
}

bool _looksLikeCompleteJsonContainer(String trimmed) {
  return (trimmed.startsWith('{') && trimmed.endsWith('}')) ||
      (trimmed.startsWith('[') && trimmed.endsWith(']'));
}

bool _decodedJsonLooksLikeToolPayload(dynamic decoded) {
  if (decoded is Map<String, dynamic>) {
    return _jsonMapLooksLikeToolPayload(decoded);
  }
  if (decoded is List) {
    return decoded.isNotEmpty &&
        decoded.every(_decodedJsonLooksLikeToolPayload);
  }
  return false;
}

bool _jsonMapLooksLikeToolPayload(Map<String, dynamic> json) {
  final keys = json.keys.map((key) => key.trim().toLowerCase()).toSet();
  final hasToolName = keys.contains('tool') ||
      keys.contains('tool_name') ||
      keys.contains('function') ||
      keys.contains('function_name') ||
      keys.contains('name');
  final hasPayload = keys.contains('arguments') ||
      keys.contains('args') ||
      keys.contains('input') ||
      keys.contains('parameters') ||
      keys.contains('params');
  if (hasToolName && hasPayload) {
    return true;
  }
  final function = json['function'];
  if (function is Map<String, dynamic>) {
    return _jsonMapLooksLikeToolPayload(function);
  }
  final toolCall = json['tool_call'] ?? json['toolCall'];
  if (toolCall is Map<String, dynamic>) {
    return _jsonMapLooksLikeToolPayload(toolCall);
  }
  return false;
}

ConversationElement? _projectConversationElementFromJson(
  Map<String, dynamic> json,
) {
  final startedAt = _jsonCreatedAt(json) ?? DateTime.now();
  final completedAt = _jsonCompletedAt(json);
  switch (_string(json['kind'] ?? json['type']).trim().toLowerCase()) {
    case 'text':
      return ConversationElement.text(
        _string(json['text']),
        startedAt: startedAt,
      )..completedAt = completedAt;
    case 'reasoning':
      return ConversationElement.reasoning(
        _string(json['text']),
        startedAt: startedAt,
      )..completedAt = completedAt;
    case 'steer_prompt':
    case 'steerprompt':
    case 'steer-prompt':
      return ConversationElement.steerPrompt(
        _string(json['text']),
        startedAt: startedAt,
      )..completedAt = completedAt;
    case 'tool':
      final rawTool = json['tool'];
      if (rawTool == null) {
        return null;
      }
      final tool = RuntimeTool.fromJson(_jsonMap(rawTool));
      return ConversationElement.tool(
        tool,
        startedAt: _jsonCreatedAt(json) ?? tool.createdAt ?? DateTime.now(),
      )..completedAt = completedAt;
    default:
      return null;
  }
}
