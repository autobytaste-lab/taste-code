// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of 'runtime_models.dart';

class ChatTurnMessageTimestamps {
  const ChatTurnMessageTimestamps({
    required this.userStartedAt,
    required this.assistantStartedAt,
  });

  final DateTime userStartedAt;
  final DateTime assistantStartedAt;
}

/// Long assistant turns can stream hundreds of KB/MB of text while agent/tool
/// loops run. Keep the on-screen representation bounded; the raw [ChatMessage]
/// text buffer still retains the full response for copy/history/back-end sync.
///
/// Lowered from 24K to 8K: on long turns the per-flush cost (markdown parse +
/// element normalisation) grows with text length, and the 24K threshold let
/// CPU climb past 100% before compaction engaged. 8K keeps the visible tail
/// tight while still showing a meaningful amount of the live response.
const int kChatLiveTextPreviewMaxChars = 8000;
const int kChatCompletedTextPreviewMaxChars = 36000;
const int kChatRichMarkdownMaxChars = 48000;

/// Rendering a full completed history turn with hundreds of tool/activity
/// elements is expensive and not useful while browsing old conversation
/// context. Keep old turn transcripts summarized by default; the latest
/// completed assistant turn can still show the full work transcript.
const int kChatCompletedHistoryWorkTranscriptMaxElements = 48;

/// Once a live response has crossed [kChatLiveTextPreviewMaxChars], keep the
/// visible tail bounded and avoid rebuilding Markdown for every streamed token
/// batch. The full raw text is still retained in [ChatMessage.text] for copy,
/// final-output de-dupe, and history sync.
const int kChatLiveTextPreviewRefreshChars = 6000;
const Duration kChatLiveTextPreviewRefreshInterval = Duration(seconds: 2);

String compactChatTextForDisplay(
  String text, {
  required int maxChars,
  String label = 'output',
}) {
  if (text.length <= maxChars) {
    return text;
  }
  final tail = _tailPreservingLineBoundary(text, maxChars);
  return '[Large $label compacted: showing latest '
      '${tail.length} of ${text.length} characters to keep the UI responsive. '
      'Use Copy response for the full text.]\n\n'
      '$tail';
}

ChatTurnMessageTimestamps timestampsForOutgoingTurn({DateTime? now}) {
  final userStartedAt = now ?? DateTime.now();
  return ChatTurnMessageTimestamps(
    userStartedAt: userStartedAt,
    assistantStartedAt: userStartedAt.add(const Duration(seconds: 1)),
  );
}

class PagedActivityState {
  PagedActivityState({
    List<ConversationElement> items = const [],
    Set<String> itemIds = const {},
    this.hasOlderActivity = false,
    this.olderActivityCursor = '',
    this.activityPageSize = 8,
    this.loadingOlderActivity = false,
    this.olderActivityError = '',
  })  : items = List<ConversationElement>.of(items),
        itemIds = Set<String>.of(itemIds);

  final List<ConversationElement> items;
  final Set<String> itemIds;
  bool hasOlderActivity;
  String olderActivityCursor;
  int activityPageSize;
  bool loadingOlderActivity;
  String olderActivityError;
}

ConversationElement? _conversationElementFromPagedActivityMessage(
  ProjectChatMessage message,
) {
  if (message.elements.isNotEmpty) {
    return message.elements.first;
  }
  if (message.tools.isNotEmpty) {
    return ConversationElement.tool(message.tools.first);
  }
  if (message.reasoningText.trim().isNotEmpty) {
    return ConversationElement.reasoning(message.reasoningText);
  }
  if (message.text.trim().isNotEmpty) {
    return ConversationElement.text(message.text);
  }
  return null;
}

String _pagedActivityStableId(ProjectChatMessage message) {
  final id = message.id.trim();
  if (id.isNotEmpty) {
    return id;
  }
  if (message.seq > 0) {
    return 'activity-${message.seq}';
  }
  return 'seq:${message.seq}:${message.role}:${message.text.hashCode}';
}

List<ProjectChatMessage> _projectChatMessagesInPagedActivityDisplayOrder(
  List<ProjectChatMessage> messages,
) {
  if (messages.length < 2) {
    return messages;
  }
  final allSequenced = messages.every((message) => message.seq > 0);
  final allChronological = messages.every(
    (message) => message.hasChronologyTimestamp,
  );
  if (!allSequenced && !allChronological) {
    return messages;
  }
  final indexed = messages
      .asMap()
      .entries
      .map((entry) => (index: entry.key, message: entry.value))
      .toList();
  indexed.sort((leftEntry, rightEntry) {
    final left = leftEntry.message;
    final right = rightEntry.message;
    // Order chronologically by the authoritative createdAt first when both rows
    // carry one, with seq as the deterministic tie-breaker so equal-timestamp
    // turn rows stay in backend append order.
    if (allChronological && left.createdAt != right.createdAt) {
      final byCreatedAt = left.createdAt.compareTo(right.createdAt);
      if (byCreatedAt != 0) {
        return byCreatedAt;
      }
    }
    if (allSequenced) {
      final bySeq = left.seq.compareTo(right.seq);
      if (bySeq != 0) {
        return bySeq;
      }
    }
    return leftEntry.index.compareTo(rightEntry.index);
  });
  return indexed.map((entry) => entry.message).toList(growable: false);
}

class ChatMessage {
  ChatMessage.user(
    String text, {
    DateTime? startedAt,
    List<ChatAttachment> attachments = const [],
    this.thinkingMode = ChatThinkingMode.general,
    this.hasExplicitThinkingMode = false,
    this.finishReason = '',
    this.id = '',
    this.seq = 0,
    this.hasChronologyTimestamp = false,
  })  : role = MessageRole.user,
        attachments = List<ChatAttachment>.unmodifiable(attachments),
        conversationDisplayMode = ConversationDisplayMode.codex,
        toolCallParser = '',
        renderReasoningTextAsRaw = false,
        _textBuffer = StringBuffer(text),
        _textCache = text,
        _textLength = text.length,
        _hasNonWhitespaceText = text.trim().isNotEmpty,
        _reasoningBuffer = StringBuffer(),
        _reasoningCache = '',
        _reasoningLength = 0,
        _hasNonWhitespaceReasoning = false,
        turnDone = true,
        startedAt = startedAt ?? DateTime.now() {
    completedAt = this.startedAt;
  }

  ChatMessage.assistant(String text,
      {this.turnDone = true,
      DateTime? startedAt,
      this.conversationDisplayMode = ConversationDisplayMode.codex,
      this.toolCallParser = '',
      this.renderReasoningTextAsRaw = false,
      String reasoningText = '',
      this.finishReason = '',
      this.id = '',
      this.seq = 0,
      this.hasChronologyTimestamp = false})
      : role = MessageRole.assistant,
        attachments = const [],
        _textBuffer = StringBuffer(text),
        _textCache = text,
        _textLength = text.length,
        _hasNonWhitespaceText = text.trim().isNotEmpty,
        _reasoningBuffer = StringBuffer(reasoningText),
        _reasoningCache = reasoningText,
        _reasoningLength = reasoningText.length,
        _hasNonWhitespaceReasoning = reasoningText.trim().isNotEmpty,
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
  final bool renderReasoningTextAsRaw;
  final ChatThinkingMode thinkingMode;
  final bool hasExplicitThinkingMode;

  /// Stable backend-assigned identifier for this message (e.g. "msg-..."). Empty
  /// for transient UI status messages and live messages before the backend has
  /// assigned an id. Used as a stable React/list key and for dedup on refresh.
  String id;

  /// Monotonic sequence number assigned by the backend based on message position
  /// within the session. Zero for transient UI messages and live messages before
  /// the first backend event arrives. Used as the deterministic tie-breaker by
  /// [insertChatMessageInDisplayOrder] once [startedAt] agrees or is absent;
  /// [startedAt] (the actual message chronology) is the primary display-order key.
  int seq;

  /// Whether [startedAt] is an authoritative chronology timestamp (the actual
  /// message send/completion time) rather than a persistence row-write or
  /// optimistic UI construction time.
  ///
  /// Defaults to false. [ProjectChatMessage.toChatMessage] sets this true only
  /// when the parsed message carried a real backend chronology timestamp:
  /// assistant rows always, and user rows only when a prompt-specific alias
  /// (e.g. `promptCreatedAt`) is present. Some stores (e.g. Badger KV) write the
  /// user-prompt row after the assistant response, so the row timestamp is later
  /// than the reply and is not safe for chronological ordering. Display-order
  /// comparators consult [startedAt] only when both messages are authoritative;
  /// otherwise they fall back to [seq], and finally to [startedAt] only when
  /// neither side has a usable seq (the optimistic/live pre-backend case).
  bool hasChronologyTimestamp;
  StringBuffer _textBuffer;
  String? _textCache;
  int _textLength;
  bool _hasNonWhitespaceText;
  final StringBuffer _reasoningBuffer;
  String? _reasoningCache;
  int _reasoningLength;
  bool _hasNonWhitespaceReasoning;
  int _renderRevision = 0;

  /// Cache for the normalised display elements.
  ///
  /// The cache is **not** invalidated on every mutation. Instead, we track
  /// whether the *structure* of the element list changed (new elements added,
  /// tools changed, reasoning ended) vs. a pure *content* mutation (text
  /// appended to an existing element). Content-only mutations leave the cached
  /// list intact — the cached elements are mutable references, so their
  /// `.text` fields reflect the latest data without re-normalising.
  ///
  /// This avoids the O(n) normalisation pass on every streaming token, which
  /// was the dominant CPU hot path during long assistant turns.
  List<ConversationElement>? _displayElementsCache;

  CompletedHistoryMessageSnapshot? _completedHistorySnapshotCache;
  String? _copyTextCache;
  bool turnDone;

  /// When true, the inline streamed text should be hidden from the UI.
  /// The raw text is preserved in memory for backend sync and history.
  bool _hideInlineText = false;

  /// Active long-running streams can produce very large assistant messages.
  /// Re-rendering a huge Markdown/string on every token batch makes Flutter lag
  /// and can eventually get the web tab killed by the browser. Keep the live
  /// inline preview bounded while preserving the full raw text in the message
  /// buffer for final-output de-dupe and history sync.
  bool _liveTextPreviewCompacted = false;
  int _liveTextPreviewLastRefreshTextLength = 0;
  DateTime? _liveTextPreviewLastRefreshedAt;

  bool get liveTextPreviewCompacted => _liveTextPreviewCompacted;

  /// Whether inline streaming text should be hidden from the UI.
  /// Returns true when the turn has completed and the final summary
  /// widget should take precedence.
  bool get hideInlineText => _hideInlineText;

  DateTime? completedAt;
  DateTime? _reasoningEndedAt;
  final tools = <String, RuntimeTool>{};
  final asks = <RuntimeAsk>[];
  final elements = <ConversationElement>[];
  // Monotonic counter for synthetic keys assigned to distinct same-name
  // invocations that arrive while a previous call is still in flight (see
  // upsertTool). Keeps each invocation addressable as its own element.
  int _syntheticToolInvocations = 0;
  RuntimeWorkforce? workforce;
  TurnToolSummary? turnSummary;
  bool turnChangesReverted = false;
  bool turnChangeActionRunning = false;
  String turnChangeActionError = '';
  String finishReason;
  String activity = '';
  int ttftMs = 0;
  double tokensPerSecond = 0.0;

  /// Cursor-paged retained activity attached to a running assistant turn.
  PagedActivityState? pagedActivity;

  String get text => _textCache ??= _textBuffer.toString();

  int get textLength => _textLength;

  bool get hasNonWhitespaceText => _hasNonWhitespaceText;

  String get reasoningText => _reasoningCache ??= _reasoningBuffer.toString();

  int get reasoningTextLength => _reasoningLength;

  bool get hasNonWhitespaceReasoning => _hasNonWhitespaceReasoning;

  bool get usesLMStudioConversationDisplay =>
      conversationDisplayMode == ConversationDisplayMode.lmstudio;

  bool get usesVLLMConversationDisplay =>
      conversationDisplayMode == ConversationDisplayMode.vllm;

  bool get usesMaterializedToolConversationDisplay =>
      usesLMStudioConversationDisplay || usesVLLMConversationDisplay;

  set text(String value) {
    _textBuffer = StringBuffer(value);
    _textCache = value;
    _textLength = value.length;
    _hasNonWhitespaceText = value.trim().isNotEmpty;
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
    if (_liveTextPreviewCompacted && !usesLMStudioConversationDisplay) {
      return _copyTextCache = text.trim();
    }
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
      if (hideInlineText && index != elementsForCopy.length - 1) {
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
    if (_reasoningEndedAt != null && hasNonWhitespaceReasoning) {
      final duration = _reasoningEndedAt!.difference(startedAt);
      return duration.isNegative ? Duration.zero : duration;
    }
    return turnElapsed(now);
  }

  Duration turnElapsed([DateTime? now]) {
    final end = completedAt ?? now ?? DateTime.now();
    final duration = end.difference(startedAt);
    return duration.isNegative ? Duration.zero : duration;
  }

  void markTurnDone([DateTime? at]) {
    turnDone = true;
    completedAt ??= at ?? DateTime.now();
    _finishActiveReasoning(completedAt);
    if (_reasoningEndedAt == null && hasNonWhitespaceReasoning) {
      _reasoningEndedAt = completedAt;
    }
    activity = '';
    finishRunningTools();
    // Clear paged activity state when turn completes so stale cursors cannot
    // be reused after backing events are flushed.
    pagedActivity = null;
  }

  void setActivity(String value) {
    final compact = value.trim().replaceAll(RegExp(r'\s+'), ' ');
    if (activity == compact) {
      return;
    }
    activity = compact;
    _markRenderDirty();
  }

  void setPagedActivity(PagedActivityState state) {
    pagedActivity = state;
    _markRenderDirty();
  }

  void prependOlderPagedActivity(PagedActivityPage page) {
    final state = pagedActivity ?? PagedActivityState();
    final newItems = <ConversationElement>[];
    final newIds = <String>{};
    for (final item in _projectChatMessagesInPagedActivityDisplayOrder(
      page.items,
    )) {
      final element = _conversationElementFromPagedActivityMessage(item);
      if (element == null) {
        continue;
      }
      final stableId = _pagedActivityStableId(item);
      if (state.itemIds.contains(stableId) || !newIds.add(stableId)) {
        continue;
      }
      newItems.add(element);
    }
    state.items.insertAll(0, newItems);
    state.itemIds.addAll(newIds);
    state.hasOlderActivity = page.hasOlderActivity;
    state.olderActivityCursor = page.olderActivityCursor;
    state.activityPageSize = page.activityPageSize;
    state.loadingOlderActivity = false;
    state.olderActivityError = page.error;
    pagedActivity = state;
    _markRenderDirty();
  }

  void prependPagedActivity({
    required List<String> ids,
    required List<ConversationElement> elements,
    required bool hasOlderActivity,
    required String olderActivityCursor,
    int? activityPageSize,
  }) {
    final state = pagedActivity ??= PagedActivityState();
    final additions = <ConversationElement>[];
    for (var i = 0; i < elements.length; i += 1) {
      final id = i < ids.length ? ids[i].trim() : '';
      if (id.isNotEmpty && state.itemIds.contains(id)) {
        continue;
      }
      additions.add(elements[i]);
      if (id.isNotEmpty) {
        state.itemIds.add(id);
      }
    }
    if (additions.isNotEmpty) {
      state.items.insertAll(0, additions);
    }
    state.hasOlderActivity = hasOlderActivity;
    state.olderActivityCursor = olderActivityCursor.trim();
    if (activityPageSize != null && activityPageSize > 0) {
      state.activityPageSize = activityPageSize;
    }
    state.loadingOlderActivity = false;
    state.olderActivityError = '';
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
        if (element.kind != ConversationElementKind.tool) {
          continue;
        }
        final elementTool = element.tool;
        if (element.toolKey == entry.key ||
            elementTool?.key == entry.key ||
            elementTool?.id == tool.id && tool.id.trim().isNotEmpty ||
            elementTool?.name == tool.name &&
                _runtimeToolInputIdentity(elementTool!) ==
                    _runtimeToolInputIdentity(tool)) {
          element.tool = finished;
        }
      }
      changed = true;
    }
    // vLLM/tool-parser display parsing can materialize tool elements from raw
    // assistant text using synthetic keys that are not present in [tools]. Once
    // the assistant turn is marked done, those parsed rows are completed too;
    // clear any leftover per-element running flag so the conversation view does
    // not keep showing a spinner after the backend tool run has finished.
    for (final element in elements) {
      if (element.kind != ConversationElementKind.tool) {
        continue;
      }
      final tool = element.tool;
      if (tool == null || !tool.running) {
        continue;
      }
      element.tool = tool.copyWith(running: false);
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

  /// Hides the streamed text from inline display while preserving it in memory.
  /// Called when a turn completes and the final summary widget takes over.
  void collapseInlineText() {
    if (_hideInlineText) {
      return; // Already collapsed
    }
    _hideInlineText = true;
    _markRenderDirty();
  }

  /// Resets the hide flag if the message content is updated after collapse.
  /// This prevents stale UI state if the message is modified later.
  void resetHideInlineText() {
    if (_hideInlineText) {
      _hideInlineText = false;
      _markRenderDirty();
    }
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
            tools,
          )
        : _fallbackConversationElementsForDisplay(this);
    return _displayElementsCache = value;
  }

  bool appendText(String value, {DateTime? startedAt, DateTime? receivedAt}) {
    if (value.isEmpty) {
      return false;
    }
    final renderRevisionBefore = _renderRevision;
    final timestamp = startedAt ?? receivedAt;
    _finishActiveReasoning(timestamp);
    final target = elements.isEmpty ? null : elements.last;
    final needsTurnBreak = target != null &&
        target.kind != ConversationElementKind.text &&
        hasNonWhitespaceText &&
        !text.endsWith('\n') &&
        !value.startsWith('\n');
    final bufferValue = needsTurnBreak ? '\n$value' : value;
    _textBuffer.write(bufferValue);
    _textLength += bufferValue.length;
    _hasNonWhitespaceText = _hasNonWhitespaceText || value.trim().isNotEmpty;
    _textCache = null;
    if (target != null && target.kind == ConversationElementKind.text) {
      var textToAppend = value;
      if (usesVLLMConversationDisplay && value.startsWith(target.text)) {
        textToAppend = value.substring(target.text.length);
      }
      target.appendText(textToAppend);
      _markRenderDirty();
      return _renderRevision != renderRevisionBefore;
    }
    elements.add(ConversationElement.text(value, startedAt: timestamp));
    _markRenderDirty();
    return _renderRevision != renderRevisionBefore;
  }

  bool appendLiveTextPreviewBounded(
    String value, {
    DateTime? startedAt,
    DateTime? receivedAt,
    int maxPreviewChars = kChatLiveTextPreviewMaxChars,
    bool forcePreviewRefresh = false,
  }) {
    final renderRevisionBefore = _renderRevision;
    if (_liveTextPreviewCompacted && !turnDone) {
      _appendRawStreamingTextOnly(value,
          startedAt: startedAt, receivedAt: receivedAt);
    } else {
      appendText(value, startedAt: startedAt, receivedAt: receivedAt);
    }
    if (turnDone || textLength <= maxPreviewChars) {
      return _renderRevision != renderRevisionBefore;
    }
    _refreshLiveTextPreviewIfNeeded(
      maxPreviewChars: maxPreviewChars,
      force: forcePreviewRefresh,
    );
    return _renderRevision != renderRevisionBefore;
  }

  void _appendRawStreamingTextOnly(
    String value, {
    DateTime? startedAt,
    DateTime? receivedAt,
  }) {
    if (value.isEmpty) {
      return;
    }
    _finishActiveReasoning(startedAt ?? receivedAt);
    _textBuffer.write(value);
    _textLength += value.length;
    _hasNonWhitespaceText = _hasNonWhitespaceText || value.trim().isNotEmpty;
    _textCache = null;
    _copyTextCache = null;
  }

  void refreshLiveTextPreview({
    int maxPreviewChars = kChatLiveTextPreviewMaxChars,
    bool force = true,
  }) {
    if (!_liveTextPreviewCompacted || textLength <= maxPreviewChars) {
      return;
    }
    _refreshLiveTextPreviewIfNeeded(
      maxPreviewChars: maxPreviewChars,
      force: force,
    );
  }

  void _refreshLiveTextPreviewIfNeeded({
    required int maxPreviewChars,
    bool force = false,
    DateTime? now,
  }) {
    if (textLength <= maxPreviewChars) {
      return;
    }
    final currentTime = now ?? DateTime.now();
    if (_liveTextPreviewCompacted && !force) {
      final charsSinceRefresh =
          textLength - _liveTextPreviewLastRefreshTextLength;
      final refreshedAt = _liveTextPreviewLastRefreshedAt;
      final elapsed = refreshedAt == null
          ? kChatLiveTextPreviewRefreshInterval
          : currentTime.difference(refreshedAt);
      if (charsSinceRefresh < kChatLiveTextPreviewRefreshChars &&
          elapsed < kChatLiveTextPreviewRefreshInterval) {
        // Preserve the full raw text above, but leave the visible preview and
        // render revision untouched. This avoids reparsing/rebuilding large
        // Markdown on every streamed chunk during long tool/agent loops.
        _copyTextCache = null;
        return;
      }
    }
    final fullText = text;
    final preview = compactChatTextForDisplay(
      fullText,
      maxChars: maxPreviewChars,
      label: 'live output',
    );
    _replaceVisibleTextElementsWithPreview(preview);
    _liveTextPreviewCompacted = true;
    _liveTextPreviewLastRefreshTextLength = textLength;
    _liveTextPreviewLastRefreshedAt = currentTime;
  }

  void restoreFullTextAfterLivePreviewCompaction({
    bool boundedForDisplay = false,
    int maxPreviewChars = kChatCompletedTextPreviewMaxChars,
  }) {
    if (!_liveTextPreviewCompacted) {
      return;
    }
    final fullText = text;
    final displayText = boundedForDisplay
        ? compactChatTextForDisplay(
            fullText,
            maxChars: maxPreviewChars,
            label: 'final response',
          )
        : fullText;
    _replaceVisibleTextElementsWithPreview(displayText);
    _liveTextPreviewCompacted = boundedForDisplay;
    _liveTextPreviewLastRefreshTextLength = textLength;
    _liveTextPreviewLastRefreshedAt = DateTime.now();
  }

  void _replaceVisibleTextElementsWithPreview(String preview) {
    elements.removeWhere(
      (element) => element.kind == ConversationElementKind.text,
    );
    if (preview.trim().isNotEmpty) {
      var insertIndex = 0;
      while (insertIndex < elements.length &&
          elements[insertIndex].kind == ConversationElementKind.reasoning) {
        insertIndex++;
      }
      elements.insert(insertIndex, ConversationElement.text(preview));
    }
    _markRenderDirty();
  }

  void appendReasoning(String value) {
    if (value.trim().isEmpty) {
      return;
    }
    _reasoningBuffer.write(value);
    _reasoningLength += value.length;
    _hasNonWhitespaceReasoning = true;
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

  void appendSteerPrompt(String value) {
    if (value.trim().isEmpty) {
      return;
    }
    _finishActiveReasoning();
    elements.add(ConversationElement.steerPrompt(value));
    _markRenderDirty();
  }

  void replaceText(String value) {
    text = value;
    elements.removeWhere(
      (element) => element.kind == ConversationElementKind.text,
    );
    if (value.trim().isEmpty) {
      return;
    }
    var insertIndex = 0;
    while (insertIndex < elements.length &&
        elements[insertIndex].kind == ConversationElementKind.reasoning) {
      insertIndex++;
    }
    elements.insert(insertIndex, ConversationElement.text(value));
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

  void upsertTool(RuntimeTool tool, {DateTime? receivedAt}) {
    var previousKey = tool.key;
    var previous = tools[previousKey];
    // A name-keyed (id-less) tool that arrives while a previous tool with the
    // same name is still a fresh in-flight start (running, no output yet) is a
    // *new* invocation — e.g. the model calls Bash twice with the same input in
    // one turn. Without this guard the second call would overwrite the first
    // tool's element (both share the name key) and the two distinct tool groups
    // would collapse into one. Give the new invocation a unique synthetic key so
    // it appends as its own element instead of merging in place.
    var forkedFreshInvocation = false;
    if (previous != null &&
        tool.id.trim().isNotEmpty &&
        previous.id.trim() == tool.id.trim() &&
        !previous.running &&
        _hasElementsAfterToolKey(previousKey)) {
      final syntheticKey = '${tool.id}#${_nextSyntheticToolInvocationId()}';
      tool = tool.copyWith(id: syntheticKey);
      previousKey = tool.key;
      previous = null;
      forkedFreshInvocation = true;
    }
    // vLLM/tool-parser fallback events can arrive as already-completed
    // anonymous tool calls (no backend id). In that shape RuntimeTool.key is
    // just the tool name, so a later same-name call in the same assistant turn
    // would merge into the completed prior call and replace its row. Only a
    // running prior anonymous call should be completed in place; once the prior
    // same-name call is no longer running, treat this anonymous event as a new
    // invocation and give it a stable synthetic key so it renders on its own
    // line below the preceding assistant/tool content.
    if (previous != null &&
        tool.id.trim().isEmpty &&
        previous.id.trim().isEmpty &&
        !previous.running &&
        !_runtimeToolIsFreshStart(tool)) {
      final equivalentKey = _findEquivalentRuntimeToolKey(tools, tool);
      if (equivalentKey != null) {
        previousKey = equivalentKey;
        previous = tools[equivalentKey];
        if (previous != null && previous.id.trim().isNotEmpty) {
          tool = tool.copyWith(id: previous.id);
        }
      } else {
        final syntheticKey = '${tool.name}#${_nextSyntheticToolInvocationId()}';
        tool = tool.copyWith(id: syntheticKey);
        previousKey = tool.key;
        previous = null;
        forkedFreshInvocation = true;
      }
    }
    if (previous != null &&
        tool.id.trim().isEmpty &&
        previous.id.trim().isEmpty &&
        previous.running &&
        previous.output.trim().isEmpty &&
        _runtimeToolIsFreshStart(tool)) {
      final syntheticKey = '${tool.name}#${_nextSyntheticToolInvocationId()}';
      tool = tool.copyWith(id: syntheticKey);
      previousKey = tool.key;
      previous = null;
      forkedFreshInvocation = true;
    }
    if (previous != null &&
        tool.id.trim().isEmpty &&
        previous.id.trim().isEmpty &&
        previous.running &&
        !tool.running) {
      final incomingIdentity = _runtimeToolInputIdentity(tool);
      final previousIdentity = _runtimeToolInputIdentity(previous);
      if (incomingIdentity.isNotEmpty &&
          previousIdentity.isNotEmpty &&
          incomingIdentity != previousIdentity) {
        // The plain name key belongs to a different running invocation. Clear
        // the direct match so the stricter equivalent-key lookup below can find
        // the intended synthetic-key invocation, or append a separate completed
        // row if no unambiguous equivalent exists.
        previous = null;
      } else if (incomingIdentity.isEmpty &&
          _hasMultipleRunningRuntimeToolsByName(tools, tool.name)) {
        // A completed anonymous fallback with no input cannot identify which of
        // several same-name running calls it completes. Do not guess by updating
        // the call that happens to still use the plain name key; render the
        // completed fallback as a separate row and leave both running
        // placeholders intact.
        final syntheticKey = '${tool.name}#${_nextSyntheticToolInvocationId()}';
        tool = tool.copyWith(id: syntheticKey);
        previousKey = tool.key;
        previous = null;
        forkedFreshInvocation = true;
      }
    }
    if (!forkedFreshInvocation && previous == null) {
      final equivalentKey = _findEquivalentRuntimeToolKey(tools, tool);
      if (equivalentKey != null) {
        previousKey = equivalentKey;
        previous = tools[equivalentKey];
        if (previous != null && previous.id.trim().isNotEmpty) {
          tool = tool.copyWith(id: previous.id);
        }
      }
    }
    if (!forkedFreshInvocation && previous == null) {
      final runningKey = _findSoleRunningRuntimeToolKeyByName(tools, tool);
      if (runningKey != null) {
        previousKey = runningKey;
        previous = tools[runningKey];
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
    if (!forkedFreshInvocation && !elementByKey && newKey != merged.name) {
      final nameKeyPrevious = tools[merged.name];
      // Only migrate a name-keyed entry onto an id-keyed one when this is the
      // same invocation completing (incoming carries an id/output, i.e. it is
      // not itself a fresh in-flight start). Two fresh starts are distinct
      // invocations and must remain separate elements. See upsertTool's
      // fresh-start guard.
      if (nameKeyPrevious != null &&
          !_runtimeToolIdCompletionIsAmbiguousByName(tools, tool) &&
          !_runtimeToolIsFreshStart(tool) &&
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
          _runtimeToolElementMatchesInvocation(
            element,
            merged,
            newKey: newKey,
            previousKey: previousKey,
            allowPlainNameFallback: previous != null && newKey != merged.name,
          )) {
        final replacement = ConversationElement.tool(
          merged,
          startedAt: element.startedAt,
        )..completedAt = element.completedAt;
        elements[i] = replacement;
        _markRenderDirty();
        return;
      }
    }
    elements.add(ConversationElement.tool(merged, startedAt: receivedAt));
    _markRenderDirty();
  }

  bool _hasElementsAfterToolKey(String toolKey) {
    for (var i = elements.length - 1; i >= 0; i -= 1) {
      final element = elements[i];
      if (element.kind == ConversationElementKind.tool &&
          element.toolKey == toolKey) {
        return i < elements.length - 1;
      }
    }
    return false;
  }

  int _nextSyntheticToolInvocationId() => ++_syntheticToolInvocations;

  void appendAsk(RuntimeAsk ask) {
    asks.add(ask);
    _finishActiveReasoning();
    elements.add(ConversationElement.ask(ask));
    _markRenderDirty();
  }
}

bool _runtimeToolElementMatchesInvocation(
  ConversationElement element,
  RuntimeTool incoming, {
  required String newKey,
  required String previousKey,
  required bool allowPlainNameFallback,
}) {
  if (element.toolKey == newKey || element.toolKey == previousKey) {
    return true;
  }
  if (!allowPlainNameFallback || element.toolKey != incoming.name) {
    return false;
  }
  final elementTool = element.tool;
  if (elementTool == null) {
    return false;
  }
  if (elementTool.id.trim().isNotEmpty &&
      incoming.id.trim().isNotEmpty &&
      elementTool.id.trim() == incoming.id.trim()) {
    return true;
  }
  final elementIdentity = _runtimeToolInputIdentity(elementTool);
  final incomingIdentity = _runtimeToolInputIdentity(incoming);
  return elementIdentity.isNotEmpty && elementIdentity == incomingIdentity;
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
    // Two fresh in-flight starts with the same name/input are distinct
    // invocations (e.g. the model calls Bash twice in one turn). Don't merge
    // them — let the caller append the incoming tool as its own element.
    if (_runtimeToolIsFreshStart(existing) &&
        _runtimeToolIsFreshStart(incoming)) {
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

bool _hasMultipleRunningRuntimeToolsByName(
  Map<String, RuntimeTool> tools,
  String name,
) {
  final trimmedName = name.trim();
  if (trimmedName.isEmpty) {
    return false;
  }
  var count = 0;
  for (final tool in tools.values) {
    if (tool.running && tool.name.trim() == trimmedName) {
      count += 1;
      if (count > 1) {
        return true;
      }
    }
  }
  return false;
}

String? _findSoleRunningRuntimeToolKeyByName(
  Map<String, RuntimeTool> tools,
  RuntimeTool incoming,
) {
  if (incoming.running) {
    return null;
  }
  final incomingName = incoming.name.trim();
  if (incomingName.isEmpty) {
    return null;
  }
  String? match;
  for (final entry in tools.entries) {
    final existing = entry.value;
    if (!existing.running || existing.name.trim() != incomingName) {
      continue;
    }
    // If the completed fallback event has an input, prefer the stricter
    // equivalence path above. This name-only fallback is for vLLM/tool-parser
    // completions that carry only the tool name + output after a single
    // anonymous start frame; with exactly one in-flight same-name call, updating
    // that row is safer than rendering a duplicate completed row beside a
    // permanently-running placeholder. vLLM-compatible providers may also add
    // an id only on the completion frame, while the start frame was anonymous;
    // keep this fallback available for that id-bearing completion shape too.
    if (incoming.input.trim().isNotEmpty &&
        _runtimeToolInputIdentity(existing).isNotEmpty &&
        _runtimeToolInputIdentity(existing) !=
            _runtimeToolInputIdentity(incoming)) {
      continue;
    }
    if (match != null) {
      return null;
    }
    match = entry.key;
  }
  return match;
}

bool _runtimeToolIdCompletionIsAmbiguousByName(
  Map<String, RuntimeTool> tools,
  RuntimeTool incoming,
) {
  return incoming.id.trim().isNotEmpty &&
      !incoming.running &&
      _hasMultipleRunningRuntimeToolsByName(tools, incoming.name);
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

/// A tool event that only carries its name/input and no result yet — the
/// opening "tool started" frame of a brand-new *anonymous* invocation (no id,
/// no output). Once an id arrives the tool is addressable and is treated as the
/// same invocation being enriched/completed, not a fresh start.
bool _runtimeToolIsFreshStart(RuntimeTool tool) {
  return tool.id.trim().isEmpty &&
      tool.running &&
      tool.output.trim().isEmpty &&
      !tool.isError &&
      tool.imagePaths.isEmpty &&
      tool.imageUrls.isEmpty &&
      tool.displayMetadata == null;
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

ConversationElement _displayElementWithRuntimeToolState(
  ConversationElement element,
  _RuntimeToolDisplayMatcher runtimeToolMatcher,
) {
  if (element.kind != ConversationElementKind.tool) {
    return element;
  }
  final displayTool = element.tool;
  if (displayTool == null) {
    return element;
  }
  final runtimeTool = runtimeToolMatcher.match(displayTool);
  if (runtimeTool == null) {
    return element;
  }
  final merged = mergeRuntimeTool(displayTool, runtimeTool);
  if (merged.id == displayTool.id &&
      merged.name == displayTool.name &&
      merged.input == displayTool.input &&
      merged.output == displayTool.output &&
      merged.running == displayTool.running &&
      merged.isError == displayTool.isError &&
      merged.imagePaths == displayTool.imagePaths &&
      merged.imageUrls == displayTool.imageUrls &&
      merged.displayMetadata == displayTool.displayMetadata) {
    return element;
  }
  final replacement = ConversationElement.tool(
    merged,
    startedAt: element.startedAt,
  )..completedAt = element.completedAt;
  return replacement;
}

class _RuntimeToolDisplayMatcher {
  _RuntimeToolDisplayMatcher(Map<String, RuntimeTool> runtimeTools)
      : _runtimeTools = runtimeTools;

  final Map<String, RuntimeTool> _runtimeTools;
  final Set<String> _consumedKeys = <String>{};

  Iterable<RuntimeTool> get unconsumedTools sync* {
    for (final entry in _runtimeTools.entries) {
      if (!_consumedKeys.contains(entry.key)) {
        yield entry.value;
      }
    }
  }

  RuntimeTool? match(RuntimeTool displayTool) {
    if (_runtimeTools.isEmpty) {
      return null;
    }
    final byKey = _runtimeTools[displayTool.key];
    if (byKey != null) {
      _consumedKeys.add(displayTool.key);
      return byKey;
    }
    final displayIdentity = _runtimeToolInputIdentity(displayTool);
    final exactId = displayTool.id.trim();
    if (exactId.isNotEmpty) {
      for (final entry in _runtimeTools.entries) {
        if (_consumedKeys.contains(entry.key)) {
          continue;
        }
        final runtimeTool = entry.value;
        if (runtimeTool.id.trim() == exactId &&
            runtimeTool.name.trim() == displayTool.name.trim()) {
          _consumedKeys.add(entry.key);
          return runtimeTool;
        }
      }
    }
    String? fallbackKey;
    RuntimeTool? fallback;
    for (final entry in _runtimeTools.entries) {
      if (_consumedKeys.contains(entry.key)) {
        continue;
      }
      final runtimeTool = entry.value;
      if (runtimeTool.name.trim() != displayTool.name.trim()) {
        continue;
      }
      if (displayIdentity.isNotEmpty &&
          _runtimeToolInputIdentity(runtimeTool) != displayIdentity) {
        continue;
      }
      if (displayIdentity.isEmpty && displayTool.input.trim().isNotEmpty) {
        continue;
      }
      fallbackKey = entry.key;
      fallback = runtimeTool;
      break;
    }
    if (fallbackKey != null) {
      _consumedKeys.add(fallbackKey);
    }
    return fallback;
  }
}

/// Optimized version of [ConversationElement.normaliseForDisplay] that uses
/// O(n) hash-based dedup instead of the previous O(n²) backwards list walk.
///
/// For conversations with hundreds of tool calls and text blocks, this reduces
/// per-event normalization from ~40,000 comparisons down to ~200 hash lookups.
List<ConversationElement> _normalisedConversationElementsForDisplay(
  List<ConversationElement> source,
  ConversationDisplayMode displayMode,
  String toolCallParser,
  Map<String, RuntimeTool> runtimeTools,
) {
  var changed = false;
  final out = <ConversationElement>[];
  final textRun = StringBuffer();
  final runtimeToolMatcher = _RuntimeToolDisplayMatcher(runtimeTools);

  // O(n) dedup: track seen text content by hash to avoid quadratic scanning.
  // Keys are (kind, trimmedText) tuples. Text identity is scoped to the
  // current tool-delimited segment so repeated answer text after a tool result
  // still renders as the post-tool assistant response.
  final seenTextHashes = <_TextDedupKey, int>{};
  final latestTextIndexByKind = <ConversationElementKind, int>{};

  void rememberTextElement(int index) {
    final element = out[index];
    final text = element.text.trim();
    if (text.isEmpty) {
      return;
    }
    seenTextHashes[_TextDedupKey(element.kind, text)] = text.hashCode;
    latestTextIndexByKind[element.kind] = index;
  }

  void resetTextDedupScope() {
    seenTextHashes.clear();
    latestTextIndexByKind.clear();
  }

  void addDisplayElement(ConversationElement element) {
    if (element.kind == ConversationElementKind.steerPrompt &&
        chatTextIsHiddenAttachedContextPrompt(element.text)) {
      changed = true;
      return;
    }
    final displayElement = _displayElementWithRuntimeToolState(
      element,
      runtimeToolMatcher,
    );
    if (!identical(displayElement, element)) {
      changed = true;
    }
    element = displayElement;
    if (element.kind == ConversationElementKind.tool &&
        !_runtimeToolHasDisplayData(element.tool)) {
      changed = true;
      return;
    }
    if (element.kind == ConversationElementKind.tool) {
      out.add(element);
      resetTextDedupScope();
      return;
    }

    // O(n) dedup using hash-based lookup instead of quadratic list walk.
    // Reasoning still scans the full list (vLLM sends reasoning at the start
    // of a turn and should never repeat it), but text and most cases use hash.
    if (element.text.trim().isNotEmpty) {
      final newText = element.text.trim();
      final isReasoning = element.kind == ConversationElementKind.reasoning;

      if (isReasoning) {
        // Reasoning: full list scan (existing logic) for correctness.
        for (var i = out.length - 1; i >= 0; i--) {
          final existing = out[i];
          if (existing.kind == ConversationElementKind.tool) break;
          if (existing.kind != element.kind) continue;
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
          if (newText.contains(existingText)) {
            changed = true;
            return;
          }
        }
      } else {
        // Text and other kinds: use O(1) hash lookup for the common case.
        final key = _TextDedupKey(element.kind, newText);
        final prevHash = newText.hashCode;

        // Check if we've seen this exact text before (dedup identical).
        if (seenTextHashes.containsKey(key)) {
          // Exact duplicate — skip.
          changed = true;
          return;
        }

        // For streaming text, check if the last element of this kind is a
        // prefix (cumulative delta) and coalesce if so.
        final latestIndex = latestTextIndexByKind[element.kind];
        if (latestIndex != null &&
            latestIndex >= 0 &&
            latestIndex < out.length) {
          final latestText = out[latestIndex].text.trim();
          if (prevHash == latestText.hashCode) {
            // Identical — already tracked.
            changed = true;
            return;
          }
          if (newText.startsWith(latestText)) {
            // Cumulative delta — append only the new suffix, even when another
            // kind (for example vLLM reasoning) was interleaved between text
            // chunks.
            out[latestIndex].appendText(newText.substring(latestText.length));
            rememberTextElement(latestIndex);
            changed = true;
            return;
          }
          if (latestText.startsWith(newText)) {
            // Out-of-order delta — treat as no-op.
            changed = true;
            return;
          }
        }

        // Track this text for future dedup checks.
        seenTextHashes[key] = prevHash;
      }
    }

    // Coalesce consecutive elements of the same kind.
    if (element.text.trim().isNotEmpty &&
        out.isNotEmpty &&
        out.last.kind == element.kind) {
      if (element.kind == ConversationElementKind.reasoning) {
        final existingText = out.last.text.trim();
        final newText = element.text.trim();
        if (existingText == newText) {
          changed = true;
          return;
        }
        if (newText.startsWith(existingText)) {
          out.last.appendText(newText.substring(existingText.length));
          rememberTextElement(out.length - 1);
          changed = true;
          return;
        }
        if (existingText.startsWith(newText)) {
          changed = true;
          return;
        }
      }
      if (element.kind == ConversationElementKind.text) {
        out.last.appendText(element.text);
        rememberTextElement(out.length - 1);
        changed = true;
        return;
      }
    }

    out.add(element);
    rememberTextElement(out.length - 1);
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

/// Dedup key: (kind, trimmedText). Used for O(1) dedup of display elements.
class _TextDedupKey {
  const _TextDedupKey(this.kind, this.text);
  final ConversationElementKind kind;
  final String text;

  @override
  bool operator ==(Object other) =>
      identical(this, other) ||
      other is _TextDedupKey && kind == other.kind && text == other.text;

  @override
  int get hashCode => kind.hashCode ^ text.hashCode;
}

String _tailPreservingLineBoundary(String text, int maxChars) {
  if (text.length <= maxChars) {
    return text;
  }
  final start = text.length - maxChars;
  final newline = text.indexOf('\n', start);
  if (newline >= 0 && newline + 1 < text.length) {
    return text.substring(newline + 1);
  }
  return text.substring(start);
}

List<ConversationElement> _fallbackConversationElementsForDisplay(
  ChatMessage message,
) {
  if (message.usesVLLMConversationDisplay) {
    // When the text already starts with a <think> tag, _vLLMConversationElementsForText
    // will extract the reasoning content from it. Skip the explicit reasoningText
    // element to prevent duplicating the same reasoning content.
    final textContainsThinkTag =
        RegExp(r'\u003c\s*think(?:ing)?\b', caseSensitive: false)
            .hasMatch(message.text);
    final toolParserParsed = _conversationToolParserElementsForText(
      message.text,
      message.toolCallParser,
    );
    final textElements = toolParserParsed.changed
        ? toolParserParsed.elements
        : _vLLMConversationElementsForText(message.text);
    final runtimeToolMatcher = _RuntimeToolDisplayMatcher(message.tools);
    final reconciledTextElements = textElements
        .map((element) =>
            _displayElementWithRuntimeToolState(element, runtimeToolMatcher))
        .toList(growable: false);
    return List<ConversationElement>.unmodifiable([
      if (message.reasoningText.trim().isNotEmpty && !textContainsThinkTag)
        ConversationElement.reasoning(
          _normaliseVLLMDisplaySegment(message.reasoningText),
        ),
      ...reconciledTextElements,
      for (final tool in runtimeToolMatcher.unconsumedTools)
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
        message.elements.isEmpty
            ? _normaliseAssistantTextForDisplay(message.text)
            : message.elements
                .where(
                    (element) => element.kind == ConversationElementKind.text)
                .map((element) => element.normalisedAssistantTextForDisplay)
                .join(),
      ),
    for (final tool in message.tools.values.toList())
      if (_runtimeToolHasDisplayData(tool)) ConversationElement.tool(tool),
    for (final ask in message.asks) ConversationElement.ask(ask),
  ]);
}
