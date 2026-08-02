// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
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
  late final ConversationFeedController feedController =
      ConversationFeedController(conversationId: canonicalChatHistoryId(id));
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
  // Legacy public state name used across the UI domain.
  // ignore: non_constant_identifier_names
  bool AutoByTasteBootstrapped = false;
  bool contextOverLimitNoticeShown = false;
  String activeInput = '';
  String status;
  String hydrationError = '';
  final compactionNoticeKeys = <String>{};

  bool get hasRetryableHydrationError => hydrationError.trim().isNotEmpty;

  /// Snapshot of [resolvedTitle] captured before this chat's message bodies
  /// were compacted out of memory. Lets the sidebar keep showing a stable title
  /// for an inactive chat whose [messages] have been cleared.
  String? compactedTitle;

  /// Snapshot of [preview] captured at compaction time (see [compactedTitle]).
  String? compactedPreview;

  /// When true, [messages]/[toolFeed]/[activeAssistant] have been cleared to
  /// reclaim memory; the chat will re-hydrate from the store when reopened.
  bool get isBodyCompacted => _bodyCompacted;
  bool _bodyCompacted = false;

  /// Whether there are more messages before the current window (truncated view).
  bool hasMoreBefore;

  /// Total message count from the backend, or 0 if unknown.
  int totalBackendMessages;

  /// Highest backend sequence included in the current hydrated/materialized view.
  int loadedThroughSeq = 0;

  /// True when the backend says this conversation still has a running turn.
  bool runningFromBackend = false;

  /// First backend sequence owned by the current active turn. Zero means unknown.
  int activeTurnStartSeq = 0;

  /// Last backend sequence for the active turn. Zero while the turn is still open
  /// or when the backend has not reported a terminal boundary.
  int activeTurnLastSeq = 0;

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

  int get userCount =>
      messages.where((message) => message.role == MessageRole.user).length;

  int get assistantCount =>
      messages.where((message) => message.role == MessageRole.assistant).length;

  int get messageCount => userCount + assistantCount;

  String get resolvedTitle {
    if (messages.isEmpty) {
      final compacted = compactedTitle;
      if (compacted != null && compacted.isNotEmpty) {
        return compacted;
      }
    }
    for (final message in messages) {
      if (message.role == MessageRole.user && message.text.trim().isNotEmpty) {
        return previewText(message.text, max: 72);
      }
    }
    return title;
  }

  String get preview {
    if (messages.isEmpty) {
      final compacted = compactedPreview;
      if (compacted != null && compacted.isNotEmpty) {
        return compacted;
      }
    }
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
    return isEmptyOutgoingTurnShell &&
        activeSkills.isEmpty &&
        !AutoByTasteBootstrapped &&
        !busy;
  }

  /// Empty local conversation shell that is allowed to be promoted to a
  /// backend chat for the first outgoing turn. Unlike [isReusableEmptyChat],
  /// this remains true after the submit path reserves the chat with
  /// `busy = true` and after slash/skill setup marks the chat bootstrapped or
  /// attaches active skills. The first visible user/assistant messages have not
  /// been appended yet, so callers must avoid rendering an empty conversation
  /// surface for this transient state.
  bool get isEmptyOutgoingTurnShell {
    return messages.isEmpty &&
        toolFeed.isEmpty &&
        queuedInputs.isEmpty &&
        activeAssistant == null;
  }

  void replaceMessagesFromFeed(ConversationFeedPage page) {
    feedController.clear();
    feedController.mergeNewestPage(page);
    messages
      ..clear()
      ..addAll(feedController.visibleMessages);
    hasMoreBefore = feedController.state.hasOlder;
    markBodyHydrated();
  }

  void mergeOlderMessagesFromFeed(ConversationFeedPage page) {
    feedController.mergeOlderPage(page);
    messages
      ..clear()
      ..addAll(feedController.visibleMessages);
    hasMoreBefore = feedController.state.hasOlder;
  }

  void mergeLiveMessageIntoFeed(ChatMessage message) {
    feedController.mergeLiveMessage(message);
    messages
      ..clear()
      ..addAll(feedController.visibleMessages);
  }

  void mergeFinalizedMessageIntoFeed(
    ChatMessage message, {
    String replacesId = '',
  }) {
    feedController.mergeFinalizedMessage(message, replacesId: replacesId);
    messages
      ..clear()
      ..addAll(feedController.visibleMessages);
  }

  /// Drops the heavy in-memory message bodies, tool feed and active assistant
  /// to reclaim memory for an inactive chat. Captures a title/preview snapshot
  /// first so the sidebar continues to show this chat until it is reopened,
  /// at which point the caller re-hydrates from the conversation store/server.
  /// No-op when already compacted or while there is live work in flight.
  void compactBody() {
    if (_bodyCompacted) {
      return;
    }
    if (hasLiveWork) {
      return;
    }
    compactedTitle = resolvedTitle;
    compactedPreview = preview;
    messages.clear();
    feedController.clear();
    toolFeed.clear();
    activeAssistant = null;
    _bodyCompacted = true;
  }

  /// Marks this chat as re-hydrated (its message bodies are populated again).
  void markBodyHydrated() {
    _bodyCompacted = false;
  }
}

bool chatConversationSatisfiesHistorySummary(
  ChatConversation chat,
  ProjectChatHistoryItem summary,
) {
  final expectedMessages = summary.messageCount;
  final expectedUsers = summary.userCount;
  final expectedAssistants = summary.assistantCount;
  if (expectedMessages > 0 && chat.messageCount < expectedMessages) {
    return false;
  }
  if (expectedUsers > 0 && chat.userCount < expectedUsers) {
    return false;
  }
  if (expectedAssistants > 0 && chat.assistantCount < expectedAssistants) {
    return false;
  }
  return chat.messages.isNotEmpty ||
      expectedMessages == 0 && expectedUsers == 0 && expectedAssistants == 0;
}

/// Compact diagnostics for the order in which chat messages will render.
class ChatMessageOrderSummary {
  const ChatMessageOrderSummary({
    required this.count,
    required this.inDisplayOrder,
    required this.allSequenced,
    required this.mixedSequenced,
    required this.minSeq,
    required this.maxSeq,
    required this.seqInversions,
    required this.timeInversions,
    required this.first,
    required this.last,
  });

  final int count;
  final bool inDisplayOrder;
  final bool allSequenced;
  final bool mixedSequenced;
  final int minSeq;
  final int maxSeq;
  final int seqInversions;
  final int timeInversions;
  final String first;
  final String last;

  @override
  String toString() {
    return 'count=$count inOrder=$inDisplayOrder allSeq=$allSequenced '
        'mixedSeq=$mixedSequenced minSeq=$minSeq maxSeq=$maxSeq '
        'seqInversions=$seqInversions timeInversions=$timeInversions '
        'first=[$first] last=[$last]';
  }
}

ChatMessageOrderSummary chatMessageOrderSummary(List<ChatMessage> messages) {
  var minSeq = 0;
  var maxSeq = 0;
  var sequenced = 0;
  var seqInversions = 0;
  var timeInversions = 0;
  for (var index = 0; index < messages.length; index += 1) {
    final message = messages[index];
    if (message.seq > 0) {
      sequenced += 1;
      if (minSeq == 0 || message.seq < minSeq) {
        minSeq = message.seq;
      }
      if (message.seq > maxSeq) {
        maxSeq = message.seq;
      }
    }
    if (index > 0) {
      final previous = messages[index - 1];
      // Ordering is timestamp-first (for authoritative-chronology pairs) with
      // seq as tie-breaker. An out-of-order condition exists when an
      // authoritative-timestamp pair runs backwards, or when an
      // equal/indeterminate-timestamp pair has a seq inversion.
      final bothAuthoritative = previous.hasChronologyTimestamp &&
          message.hasChronologyTimestamp;
      final sameTime = previous.startedAt == message.startedAt;
      if (bothAuthoritative && !sameTime) {
        if (previous.startedAt.isAfter(message.startedAt)) {
          timeInversions += 1;
        }
      } else if (sameTime && previous.seq > 0 && message.seq > 0) {
        if (previous.seq > message.seq) {
          seqInversions += 1;
        }
      }
    }
  }
  return ChatMessageOrderSummary(
    count: messages.length,
    inDisplayOrder: seqInversions == 0 && timeInversions == 0,
    allSequenced: messages.isNotEmpty && sequenced == messages.length,
    mixedSequenced: sequenced > 0 && sequenced < messages.length,
    minSeq: minSeq,
    maxSeq: maxSeq,
    seqInversions: seqInversions,
    timeInversions: timeInversions,
    first: messages.isEmpty ? '' : _chatMessageOrderDebugLabel(messages.first),
    last: messages.isEmpty ? '' : _chatMessageOrderDebugLabel(messages.last),
  );
}

String chatMessageOrderTrace(
  List<ChatMessage> messages, {
  int maxItems = 12,
}) {
  if (messages.isEmpty) {
    return '[]';
  }
  final clampedMax = math.max(1, maxItems);
  final visible = messages.length <= clampedMax
      ? messages
      : <ChatMessage>[
          ...messages.take(clampedMax ~/ 2),
          ...messages.skip(messages.length - (clampedMax - clampedMax ~/ 2)),
        ];
  final labels = visible.map(_chatMessageOrderDebugLabel).join(' | ');
  return messages.length <= clampedMax
      ? labels
      : '$labels | … omitted=${messages.length - visible.length}';
}

String _chatMessageOrderDebugLabel(ChatMessage message) {
  final preview = previewText(chatMessagePreviewSource(message), max: 36)
      .replaceAll('\n', r'\n');
  return '${message.role.name}'
      '#seq=${message.seq}'
      '#at=${message.startedAt.toIso8601String()}'
      '#text=$preview';
}

/// Inserts [message] into [messages] at the correct display position.
///
/// Ordering priority:
/// 1. Compare by [ChatMessage.startedAt] ascending. The backend stamps user messages with
///    the prompt send time and assistant messages with the post-stream completion time, so
///    startedAt replays the visible turn timeline (user prompt before its assistant reply)
///    even when seq reflects append/write order that disagrees with it.
/// 2. When timestamps are equal, fall back to [ChatMessage.seq] ascending. Seq is the
///    stable backend-authoritative key across reloads, refreshes, and rotated history, and
///    keeps equal-timestamp turn rows (assistant activity + final) in deterministic order.
/// 3. Equal seq preserves existing order; callers inserting a newly-arrived equal-seq row
///    append it after existing rows.
///
/// The walk is back-to-front so the common append case (newest message) is O(1).
/// Sorts an already-materialized chat transcript into stable display order.
///
/// Full history hydration can arrive with mixed sequencing metadata. User rows
/// are especially vulnerable because legacy stores sometimes lack seq or carry
/// row-write timestamps that are later than the assistant response. The parser
/// preserves backend array order when metadata is incomplete; this normalizer is
/// an extra safety pass for complete ChatMessage lists after assistant activity
/// coalescing/reconciliation.
void normalizeChatMessagesForStableDisplay(List<ChatMessage> messages) {
  if (messages.length < 2) {
    return;
  }

  // If every materialized message has a backend seq, order chronologically by
  // the authoritative startedAt first when both sides carry one (the actual
  // message chronology), with seq as the deterministic tie-breaker. This
  // repairs rotated/paged windows where seq reflects append/write order rather
  // than the visible turn timeline, so a user prompt sent before its assistant
  // reply is never rendered below it. Rows without an authoritative timestamp
  // (e.g. Badger KV row-write times) fall through to seq ordering instead.
  if (messages.every((message) => message.seq > 0)) {
    final indexed = messages
        .asMap()
        .entries
        .map((entry) => (index: entry.key, message: entry.value))
        .toList();
    indexed.sort((leftEntry, rightEntry) {
      final left = leftEntry.message;
      final right = rightEntry.message;
      if (left.hasChronologyTimestamp &&
          right.hasChronologyTimestamp &&
          left.startedAt != right.startedAt) {
        return left.startedAt.compareTo(right.startedAt);
      }
      final bySeq = left.seq.compareTo(right.seq);
      if (bySeq != 0) {
        return bySeq;
      }
      // Duplicate seqs can span assistant activity/final rows and, in some
      // persisted histories, the next user prompt at a turn boundary. Preserve
      // the backend/materialized transcript order for equal seq values instead
      // of role-sorting, otherwise a later prompt can be moved above the
      // previous assistant final/activity rows and inherit their compacted work.
      return leftEntry.index.compareTo(rightEntry.index);
    });
    messages
      ..clear()
      ..addAll(indexed.map((entry) => entry.message));
    return;
  }

  // Mixed/legacy history must mostly preserve backend transcript order. The one
  // exception we can safely repair is the shape produced by older Badger rows:
  // an assistant reply immediately followed by its user prompt because the user
  // row was written after the assistant row or because only the assistant row
  // has seq. Move only that adjacent pair; do not globally sort mixed metadata.
  for (var index = 0; index < messages.length - 1; index++) {
    final assistant = messages[index];
    final user = messages[index + 1];
    final previous = index == 0 ? null : messages[index - 1];
    if (_chatMessagesAreRepairableAssistantUserInversion(
      assistant,
      user,
      previous: previous,
    )) {
      messages[index] = user;
      messages[index + 1] = assistant;
      if (index > 0) {
        index -= 2;
      }
    }
  }
}

bool _chatMessagesAreRepairableAssistantUserInversion(
  ChatMessage assistant,
  ChatMessage user, {
  ChatMessage? previous,
}) {
  if (assistant.role != MessageRole.assistant ||
      user.role != MessageRole.user) {
    return false;
  }
  if (user.text.trim().isEmpty) {
    return false;
  }

  // If both messages have authoritative seq and they disagree with this swap,
  // the all-sequenced branch above handles ordering. This mixed branch should
  // only repair legacy/incomplete rows.
  if (assistant.seq > 0 && user.seq > 0) {
    return user.seq <= assistant.seq;
  }

  // A prompt-specific timestamp is actual user chronology and is safe to trust;
  // row timestamps on user messages are not. If no seq is present on either
  // side, require the prompt to be no later than the assistant.
  if (assistant.seq == 0 && user.seq == 0) {
    return !user.startedAt.isAfter(assistant.startedAt);
  }

  // The most common broken mixed case: a persisted assistant has backend seq but
  // the user prompt row is legacy/id-less/seq-less and appears immediately after
  // it. If the user has an authoritative prompt timestamp, use that to prove the
  // swap. If it does not, keep the historical narrow legacy repair, but only
  // when this adjacent pair is not already preceded by a user prompt; otherwise
  // a later unsequenced prompt can be moved above the previous assistant reply.
  if (assistant.seq > 0 && user.seq == 0) {
    if (previous?.role == MessageRole.user) {
      return false;
    }
    if (assistant.hasChronologyTimestamp && user.hasChronologyTimestamp) {
      return !user.startedAt.isAfter(assistant.startedAt);
    }
    return true;
  }

  // If only the user has seq, only repair when authoritative chronology proves
  // the user belongs before the assistant row. Otherwise preserve backend order.
  return user.seq > 0 &&
      assistant.seq == 0 &&
      assistant.hasChronologyTimestamp &&
      user.hasChronologyTimestamp &&
      !user.startedAt.isAfter(assistant.startedAt);
}

void insertChatMessageInDisplayOrder(
  List<ChatMessage> messages,
  ChatMessage message,
) {
  var insertAt = messages.length;
  for (var index = messages.length - 1; index >= 0; index--) {
    final existing = messages[index];
    if (_chatMessageShouldComeBefore(existing, message)) {
      break;
    }
    insertAt = index;
  }
  messages.insert(insertAt, message);
}

int compareChatMessagesForDisplayOrder(ChatMessage a, ChatMessage b) {
  if (identical(a, b)) {
    return 0;
  }
  if (_chatMessageShouldComeBefore(a, b)) {
    return -1;
  }
  if (_chatMessageShouldComeBefore(b, a)) {
    return 1;
  }
  return 0;
}

/// Returns true when [a] should be displayed at or before [b] (i.e. [b] is not strictly
/// greater than [a]). Prefers the authoritative [ChatMessage.startedAt] (which reflects
/// the actual message chronology) when the timestamps differ; falls back to
/// [ChatMessage.seq] when they are equal, then to existing order. The backend stamps
/// user messages with the prompt send time and assistant messages with the post-stream
/// completion time, so [startedAt] replays the visible turn timeline even when seq
/// reflects append/write order that disagrees with it (e.g. rotated/vLLM history).
bool _chatMessageShouldComeBefore(ChatMessage a, ChatMessage b) {
  // Timestamp-first, but only when both messages carry an authoritative
  // chronology timestamp. User rows persisted by some stores (e.g. Badger KV)
  // carry a row-write time rather than the actual prompt send time, and
  // optimistic/live messages use construction time; trusting those here would
  // re-invert the order, so for non-authoritative rows we fall through to seq.
  if (a.hasChronologyTimestamp &&
      b.hasChronologyTimestamp &&
      a.startedAt != b.startedAt) {
    return !a.startedAt.isAfter(b.startedAt);
  }
  if (a.seq > 0 && b.seq > 0) {
    if (a.seq != b.seq) {
      return a.seq < b.seq;
    }
    // Equal backend seq values can be duplicate fragments or turn-boundary
    // collisions. Existing order is the only safe tie-breaker; callers that
    // insert a newly-arrived equal-seq row should append it after existing rows.
    return true;
  }
  // Neither side has a usable seq (optimistic/live messages before the backend
  // assigns one): fall back to startedAt so transient UI messages still order.
  return !a.startedAt.isAfter(b.startedAt);
}

void preserveLiveRuntimeStateForRefreshedChat(
  ChatConversation source,
  ChatConversation target, {
  bool backendRunning = true,
}) {
  // When the source has live work (active turn, queued inputs, workforce), the
  // display state may be stale — for example after the app resumes from
  // background, when switching chats, or during long-running turns where the
  // display-state endpoint has not yet caught up. Preserve live state only
  // while the backend still reports this chat as running; an idle backend
  // projection is authoritative and should clear stale in-memory state.
  final sourceHasOptimisticPrompt = _chatHasUnpersistedUserPrompt(source);
  if (source.hasLiveWork && (backendRunning || sourceHasOptimisticPrompt)) {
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
      final refreshedActiveAssistant = target.activeAssistant;
      if (refreshedActiveAssistant != null &&
          activeAssistant.role == MessageRole.assistant &&
          refreshedActiveAssistant.role == MessageRole.assistant &&
          (_chatMessagesRepresentSameBackendMessage(
                activeAssistant,
                refreshedActiveAssistant,
              ) ||
              _chatMessagesRepresentSameOptimisticTurnMessage(
                activeAssistant,
                refreshedActiveAssistant,
              ))) {
        _adoptBackendMessageIdentity(activeAssistant, refreshedActiveAssistant);
        _mergeRefreshedActiveAssistantPreservingLiveOrder(
          live: activeAssistant,
          refreshed: refreshedActiveAssistant,
        );
      }
      replaceRefreshedActiveAssistantMessage(target, activeAssistant);
    }
    return;
  }

  // Source has no live work: only mark idle if the backend actually says not
  // running, otherwise leave the target unchanged.
  if (!backendRunning) {
    markConversationRuntimeIdle(target);
  }
  // If backendRunning is true but source has no live work there is nothing to
  // preserve; leave the target (which already reflects the fresh backend
  // projection) as-is.
}

ChatMessage? _firstMatchingTimelineItem(
  Iterable<ChatMessage> messages,
  ChatMessage target,
) {
  for (final message in messages) {
    if (chatMessagesRepresentSameTimelineItem(message, target)) {
      return message;
    }
  }
  return null;
}

bool chatMessagesRepresentSameTimelineItem(ChatMessage a, ChatMessage b) {
  final aId = a.id.trim();
  final bId = b.id.trim();
  if (aId.isNotEmpty && bId.isNotEmpty) {
    return a.role == b.role && aId == bId;
  }
  if (a.seq > 0 && b.seq > 0) {
    if (a.role == MessageRole.assistant) {
      return _sameSeqAssistantRowsRepresentSameLogicalMessage(a, b);
    }
    return a.role == b.role && a.seq == b.seq;
  }
  return a.role == b.role &&
      a.text.trim().isNotEmpty &&
      a.text.trim() == b.text.trim() &&
      a.startedAt.difference(b.startedAt).abs() < const Duration(seconds: 2);
}

bool hydratedMessageWouldDowngradeLiveMessage(
  ChatMessage live,
  ChatMessage hydrated,
) {
  if (live.turnDone) {
    return false;
  }
  if (hydrated.text.length < live.text.length) {
    return true;
  }
  if (hydrated.reasoningText.length < live.reasoningText.length) {
    return true;
  }
  if (hydrated.tools.length < live.tools.length) {
    return true;
  }
  if (hydrated.displayElements.length < live.displayElements.length &&
      hydrated.displayElements.isEmpty) {
    return true;
  }
  return false;
}

ChatConversation mergeHydratedHistoryWithLiveSuffix(
  ChatConversation existing,
  ChatConversation hydrated,
) {
  final preserveLiveSuffix = existing.hasLiveWork &&
      (hydrated.runningFromBackend || existing.runningFromBackend) &&
      existing.hasActiveTurnBoundary;
  final hydratedCoversCompletedTurn = hydrated.hasActiveTurnBoundary &&
      hydrated.activeTurnLastSeq > 0 &&
      hydrated.loadedThroughSeq >= hydrated.activeTurnLastSeq &&
      !hydrated.runningFromBackend;

  existing.loadedThroughSeq = math.max(
    existing.loadedThroughSeq,
    hydrated.loadedThroughSeq,
  );
  existing.runningFromBackend = hydrated.runningFromBackend;
  existing.activeTurnStartSeq = hydrated.activeTurnStartSeq > 0
      ? hydrated.activeTurnStartSeq
      : existing.activeTurnStartSeq;
  existing.activeTurnLastSeq = hydrated.activeTurnLastSeq > 0
      ? hydrated.activeTurnLastSeq
      : existing.activeTurnLastSeq;
  existing.hasMoreBefore = hydrated.hasMoreBefore;
  existing.totalBackendMessages = math.max(
    existing.totalBackendMessages,
    hydrated.totalBackendMessages,
  );

  if (!preserveLiveSuffix || hydratedCoversCompletedTurn) {
    existing.messages
      ..clear()
      ..addAll(hydrated.messages);
    existing.toolFeed
      ..clear()
      ..addAll(hydrated.toolFeed);
    existing.activeAssistant = null;
    if (hydratedCoversCompletedTurn || !hydrated.runningFromBackend) {
      markConversationRuntimeIdle(existing);
    }
    normalizeChatMessagesForStableDisplay(existing.messages);
    return existing;
  }

  final activeStart = existing.activeTurnStartSeq;
  final liveSuffix = existing.messages
      .where((message) => message.seq <= 0 || message.seq >= activeStart)
      .toList(growable: false);
  final merged = <ChatMessage>[];

  for (final message in hydrated.messages) {
    if (message.seq > 0 && message.seq >= activeStart) {
      final matchingLive = _firstMatchingTimelineItem(liveSuffix, message);
      if (matchingLive != null &&
          (identical(matchingLive, existing.activeAssistant) ||
              hydratedMessageWouldDowngradeLiveMessage(
                  matchingLive, message))) {
        if (_firstMatchingTimelineItem(merged, matchingLive) == null) {
          merged.add(matchingLive);
        }
        continue;
      }
    }
    if (_firstMatchingTimelineItem(merged, message) == null) {
      merged.add(message);
    }
  }

  for (final live in liveSuffix) {
    if (_firstMatchingTimelineItem(merged, live) == null) {
      merged.add(live);
    }
  }

  existing.messages
    ..clear()
    ..addAll(merged);
  final previousActive = existing.activeAssistant;
  if (previousActive != null &&
      existing.messages.any((message) => identical(message, previousActive))) {
    existing.activeAssistant = previousActive;
  } else {
    existing.activeAssistant = _firstUndoneAssistant(existing.messages);
  }
  normalizeChatMessagesForStableDisplay(existing.messages);
  return existing;
}

ChatMessage? _firstUndoneAssistant(List<ChatMessage> messages) {
  for (final message in messages) {
    if (message.role == MessageRole.assistant && !message.turnDone) {
      return message;
    }
  }
  return null;
}

/// Reconciles a fetched projection without replacing the object owned by a
/// live stream callback. Turn listeners close over [existing], so swapping it
/// for a shallow copy would leave later events and final cleanup on a detached
/// object while the UI remained stuck on the copy's running state.
ChatConversation reconcileRefreshedChatInPlace(
  ChatConversation existing,
  ChatConversation refreshed, {
  bool backendRunning = true,
}) {
  if (identical(existing, refreshed)) {
    if (!backendRunning) {
      markConversationRuntimeIdle(existing);
    }
    return existing;
  }
  // A bounded display-state refresh can be intentionally truncated while a turn
  // is running. It is useful for restoring status/active-turn data, but it must
  // not replace a fuller hydrated in-memory transcript with only the newest
  // window. Doing so makes older messages in the currently visible running chat
  // appear to vanish until a later full hydration. Keep the fuller transcript
  // and merge any refreshed messages that are genuinely new.
  final refreshedIsPartialWindow = refreshed.hasMoreBefore ||
      (refreshed.totalBackendMessages > 0 &&
          refreshed.messages.length < refreshed.totalBackendMessages);
  final preserveFullerExistingWindow = refreshedIsPartialWindow &&
      existing.messages.isNotEmpty &&
      existing.messages.length >= refreshed.messages.length;
  if (preserveFullerExistingWindow) {
    final sourceHadLiveWork = existing.hasLiveWork;
    final sourceActiveTurnSubscription = existing.activeTurnSubscription;
    final sourceActiveTurnDone = existing.activeTurnDone;
    final sourceActiveInput = existing.activeInput;
    final sourceStopRequested = existing.stopRequested;
    final sourceQueuedInputs =
        List<QueuedChatInput>.from(existing.queuedInputs);
    final sourceInactiveStreamTextCompacted =
        existing.inactiveStreamTextCompacted;
    final sourceContextOverLimitNoticeShown =
        existing.contextOverLimitNoticeShown;
    final sourceStatus = existing.status;
    _mergeRefreshedMessagesIntoExistingWindow(existing, refreshed.messages);
    existing.toolFeed
      ..clear()
      ..addAll(refreshed.toolFeed);
    final preservedModelRoute = existing.modelRoute.isNotEmpty
        ? existing.modelRoute
        : refreshed.modelRoute;
    existing
      ..activeSkills = List<ActiveSkillRef>.from(refreshed.activeSkills)
      ..queuedInputs = List<QueuedChatInput>.from(refreshed.queuedInputs)
      ..activeTurnSubscription = refreshed.activeTurnSubscription
      ..activeTurnDone = refreshed.activeTurnDone
      ..context = refreshed.context
      ..modelRoute = preservedModelRoute
      ..busy = refreshed.busy
      ..stopRequested = refreshed.stopRequested
      ..inactiveStreamTextCompacted = refreshed.inactiveStreamTextCompacted
      ..AutoByTasteBootstrapped = refreshed.AutoByTasteBootstrapped
      ..contextOverLimitNoticeShown = refreshed.contextOverLimitNoticeShown
      ..activeInput = refreshed.activeInput
      ..status = refreshed.status
      ..hasMoreBefore = existing.hasMoreBefore || refreshed.hasMoreBefore
      ..totalBackendMessages = math.max(
        existing.totalBackendMessages,
        refreshed.totalBackendMessages,
      );
    existing.compactionNoticeKeys
      ..clear()
      ..addAll(refreshed.compactionNoticeKeys);
    _dedupeLocalOnlyUserPromptMessages(existing.messages);
    _dedupeOptimisticCompletedTurnMessages(existing.messages);
    _dedupeDuplicateRunningAssistantMessages(
      existing.messages,
      activeAssistant: existing.activeAssistant,
    );
    final previousActiveAssistant = existing.activeAssistant;
    final refreshedActiveAssistant = refreshed.activeAssistant;
    final canAdoptRefreshedActiveAssistant = previousActiveAssistant != null &&
        refreshedActiveAssistant != null &&
        _chatMessagesRepresentSameBackendMessage(
          previousActiveAssistant,
          refreshedActiveAssistant,
        ) &&
        !_refreshedMessageWouldDowngradeLiveMessage(
          previousActiveAssistant,
          refreshedActiveAssistant,
          previousActiveAssistant,
        );
    _rebindRefreshedActiveAssistant(existing, refreshedActiveAssistant);
    if (canAdoptRefreshedActiveAssistant) {
      replaceRefreshedActiveAssistantMessage(
          existing, refreshedActiveAssistant);
      existing.activeAssistant = refreshedActiveAssistant;
    }
    if (backendRunning &&
        previousActiveAssistant != null &&
        !previousActiveAssistant.turnDone &&
        existing.activeAssistant != null &&
        !identical(existing.activeAssistant, previousActiveAssistant) &&
        _refreshedMessageWouldDowngradeLiveMessage(
          previousActiveAssistant,
          existing.activeAssistant!,
          previousActiveAssistant,
        )) {
      replaceRefreshedActiveAssistantMessage(existing, previousActiveAssistant);
      existing.activeAssistant = previousActiveAssistant;
    }
    if (sourceHadLiveWork && backendRunning) {
      existing
        ..activeTurnSubscription = sourceActiveTurnSubscription
        ..activeTurnDone = sourceActiveTurnDone
        ..activeInput = sourceActiveInput
        ..stopRequested = sourceStopRequested
        ..queuedInputs = sourceQueuedInputs
        ..inactiveStreamTextCompacted = sourceInactiveStreamTextCompacted
        ..contextOverLimitNoticeShown = sourceContextOverLimitNoticeShown;
      if (sourceStatus.trim().isNotEmpty && existing.status.trim().isEmpty) {
        existing.status = sourceStatus;
      }
    }
    if (!backendRunning) {
      markConversationRuntimeIdle(existing);
    }
    return existing;
  }
  final refreshedActiveAssistant = refreshed.activeAssistant;
  final liveActiveAssistant = existing.activeAssistant;
  final preserveOptimisticLiveTurn = _chatHasUnpersistedUserPrompt(existing);
  preserveLiveRuntimeStateForRefreshedChat(
    existing,
    refreshed,
    backendRunning: backendRunning,
  );
  final activeAssistantForRebind = _activeAssistantForRefreshedRebind(
    liveActiveAssistant: liveActiveAssistant,
    refreshedActiveAssistant:
        refreshed.activeAssistant ?? refreshedActiveAssistant,
    backendRunning: backendRunning || preserveOptimisticLiveTurn,
  );
  // Capture existing user prompts before the wipe below. A user prompt is added
  // to chat.messages the moment a turn starts streaming, but some refresh
  // projections can lag persistence or return an assistant-heavy bounded window.
  // Replacing the active chat with that projection makes the main conversation
  // look like it "lost" the user request even though the prior in-memory/hydrated
  // conversation still has it. Preserve any existing user row that is not already
  // represented by the refreshed projection whenever the refresh would reduce
  // the visible user-message count.
  final preserveMissingExistingUsers = _refreshedChatWouldDropUserMessages(
    existing,
    refreshed,
  );
  final userMessagesToPreserve = <ChatMessage>[];
  for (final message in existing.messages) {
    if (message.role != MessageRole.user || message.text.trim().isEmpty) {
      continue;
    }
    if (refreshed.messages.any(
      (item) => _chatMessagesRepresentSameBackendMessage(item, message),
    )) {
      continue;
    }
    if (refreshed.messages.any(
      (item) => _chatUserMessagesHaveSameDisplayPrompt(item, message),
    )) {
      continue;
    }
    final localOnly = message.id.isEmpty && message.seq == 0;
    if (localOnly || preserveMissingExistingUsers) {
      userMessagesToPreserve.add(message);
    }
  }
  existing.messages
    ..clear()
    ..addAll(refreshed.messages);
  for (final message in userMessagesToPreserve) {
    if (existing.messages.any((item) => identical(item, message))) {
      continue;
    }
    if (existing.messages.any(
      (item) => _chatUserMessagesHaveSameDisplayPrompt(item, message),
    )) {
      continue;
    }
    final activeAssistantIndex = activeAssistantForRebind == null
        ? -1
        : existing.messages.indexWhere(
            (item) => identical(item, activeAssistantForRebind),
          );
    if (activeAssistantIndex >= 0) {
      existing.messages.insert(activeAssistantIndex, message);
    } else {
      insertChatMessageInDisplayOrder(existing.messages, message);
    }
  }
  _dedupeLocalOnlyUserPromptMessages(existing.messages);
  _dedupeOptimisticCompletedTurnMessages(existing.messages);
  existing.toolFeed
    ..clear()
    ..addAll(refreshed.toolFeed);
  final preservedModelRoute = existing.modelRoute.isNotEmpty
      ? existing.modelRoute
      : refreshed.modelRoute;
  existing
    ..activeSkills = List<ActiveSkillRef>.from(refreshed.activeSkills)
    ..queuedInputs = List<QueuedChatInput>.from(refreshed.queuedInputs)
    ..activeTurnSubscription = refreshed.activeTurnSubscription
    ..activeTurnDone = refreshed.activeTurnDone
    ..context = refreshed.context
    ..modelRoute = preservedModelRoute
    ..busy = refreshed.busy
    ..stopRequested = refreshed.stopRequested
    ..inactiveStreamTextCompacted = refreshed.inactiveStreamTextCompacted
    ..AutoByTasteBootstrapped = refreshed.AutoByTasteBootstrapped
    ..contextOverLimitNoticeShown = refreshed.contextOverLimitNoticeShown
    ..activeInput = refreshed.activeInput
    ..status = refreshed.status
    ..hasMoreBefore = refreshed.hasMoreBefore
    ..totalBackendMessages = refreshed.totalBackendMessages;
  existing.compactionNoticeKeys
    ..clear()
    ..addAll(refreshed.compactionNoticeKeys);
  _rebindRefreshedActiveAssistant(existing, activeAssistantForRebind);
  _dedupeDuplicateRunningAssistantMessages(
    existing.messages,
    activeAssistant: existing.activeAssistant,
  );
  if (backendRunning) {
    _moveRunningUserPromptBeforeActiveAssistant(existing);
  }
  // Final normalization ensures that after all merge/insert/dedupe operations,
  // the message list is in a stable, backend-order-preserving state. This is
  // the authoritative ordering pass that prevents user prompts from being
  // misplaced after assistant replies, even when seq/metadata is incomplete.
  normalizeChatMessagesForStableDisplay(existing.messages);
  return existing;
}

bool _moveRunningUserPromptBeforeActiveAssistant(ChatConversation chat) {
  final activeAssistant = chat.activeAssistant;
  if (activeAssistant == null || activeAssistant.turnDone) {
    return false;
  }
  final activeIndex = chat.messages.indexWhere(
    (message) => identical(message, activeAssistant),
  );
  if (activeIndex < 0 || activeIndex + 1 >= chat.messages.length) {
    return false;
  }
  final maybePrompt = chat.messages[activeIndex + 1];
  if (maybePrompt.role != MessageRole.user ||
      maybePrompt.text.trim().isEmpty ||
      !_chatMessagesLookLikeSameRunningTurn(maybePrompt, activeAssistant)) {
    return false;
  }
  chat.messages[activeIndex] = maybePrompt;
  chat.messages[activeIndex + 1] = activeAssistant;
  return true;
}

bool _chatMessagesLookLikeSameRunningTurn(
  ChatMessage user,
  ChatMessage assistant,
) {
  if (user.seq > 0 && assistant.seq > 0 && user.seq == assistant.seq) {
    return true;
  }
  if (user.startedAt.isAtSameMomentAs(assistant.startedAt)) {
    return true;
  }
  final delta = user.startedAt.difference(assistant.startedAt).abs();
  return delta <= const Duration(seconds: 30);
}

ChatMessage? _activeAssistantForRefreshedRebind({
  required ChatMessage? liveActiveAssistant,
  required ChatMessage? refreshedActiveAssistant,
  required bool backendRunning,
}) {
  if (!backendRunning ||
      liveActiveAssistant == null ||
      liveActiveAssistant.turnDone) {
    return refreshedActiveAssistant;
  }
  if (refreshedActiveAssistant == null) {
    return liveActiveAssistant;
  }
  if (_chatMessagesRepresentSameBackendMessage(
        liveActiveAssistant,
        refreshedActiveAssistant,
      ) &&
      _mergeRefreshedActiveAssistantPreservingLiveOrder(
        live: liveActiveAssistant,
        refreshed: refreshedActiveAssistant,
      )) {
    _adoptBackendMessageIdentity(liveActiveAssistant, refreshedActiveAssistant);
    return liveActiveAssistant;
  }
  if (_chatMessagesRepresentSameOptimisticTurnMessage(
    liveActiveAssistant,
    refreshedActiveAssistant,
  )) {
    _adoptBackendMessageIdentity(liveActiveAssistant, refreshedActiveAssistant);
    _mergeRefreshedActiveAssistantPreservingLiveOrder(
      live: liveActiveAssistant,
      refreshed: refreshedActiveAssistant,
    );
    return liveActiveAssistant;
  }
  return _refreshedMessageWouldDowngradeLiveMessage(
    liveActiveAssistant,
    refreshedActiveAssistant,
    liveActiveAssistant,
  )
      ? liveActiveAssistant
      : refreshedActiveAssistant;
}

bool _mergeRefreshedActiveAssistantPreservingLiveOrder({
  required ChatMessage live,
  required ChatMessage refreshed,
}) {
  if (live.role != MessageRole.assistant ||
      refreshed.role != MessageRole.assistant) {
    return false;
  }

  var merged = false;
  final refreshedReasoning = refreshed.reasoningText;
  final liveReasoning = live.reasoningText;
  if (refreshedReasoning.trim().isNotEmpty &&
      refreshedReasoning.length > liveReasoning.length &&
      refreshedReasoning.startsWith(liveReasoning)) {
    live.appendReasoning(refreshedReasoning.substring(liveReasoning.length));
    merged = true;
  } else if (refreshedReasoning.trim().isNotEmpty &&
      liveReasoning.trim().isEmpty &&
      !live.elements.any((element) =>
          element.kind == ConversationElementKind.reasoning &&
          _chatTextBlocksRepresentSameContent(
            element.text,
            refreshedReasoning,
          ))) {
    live.appendReasoning(refreshedReasoning);
    merged = true;
  }

  final refreshedText = refreshed.text;
  final liveText = live.text;
  if (refreshedText.trim().isNotEmpty &&
      refreshedText.length > liveText.length &&
      refreshedText.startsWith(liveText)) {
    live.appendText(refreshedText.substring(liveText.length));
    merged = true;
  } else {
    final liveTextWithoutTurnBreaks = liveText.replaceAll('\n', '');
    if (refreshedText.trim().isNotEmpty &&
        liveTextWithoutTurnBreaks.trim().isNotEmpty &&
        refreshedText.length > liveTextWithoutTurnBreaks.length &&
        refreshedText.startsWith(liveTextWithoutTurnBreaks)) {
      live.appendText(
          refreshedText.substring(liveTextWithoutTurnBreaks.length));
      merged = true;
    } else if (refreshedText.trim().isNotEmpty &&
        liveText.trim().isNotEmpty &&
        refreshedText != liveText &&
        live.elements.isEmpty &&
        refreshed.elements.isEmpty &&
        refreshedText.length >= liveText.length) {
      live.text = refreshedText;
      merged = true;
    } else if (refreshedText.trim().isNotEmpty &&
        liveText.trim().isEmpty &&
        !_assistantMessageAlreadyHasTextBlock(live, refreshedText)) {
      live.appendText(refreshedText);
      merged = true;
    }
  }

  for (final tool in refreshed.tools.values.toList()) {
    final beforeKey = _findEquivalentRuntimeToolKey(live.tools, tool) ??
        _findSoleRunningRuntimeToolKeyByName(live.tools, tool) ??
        tool.key;
    final before = live.tools[beforeKey];
    live.upsertTool(tool);
    merged = merged || before != live.tools[tool.key];
  }
  for (final ask in refreshed.asks) {
    final alreadyPresent = live.asks.any((existing) =>
        (existing.id.trim().isNotEmpty && existing.id == ask.id) ||
        (existing.question.trim().isNotEmpty &&
            existing.question == ask.question));
    if (!alreadyPresent) {
      live.appendAsk(ask);
      merged = true;
    }
  }
  if (refreshed.activity.trim().isNotEmpty &&
      !_shouldSuppressDisplayStateActivityStatus(refreshed.activity)) {
    live.setActivity(refreshed.activity);
    merged = true;
  }
  if (refreshed.finishReason.trim().isNotEmpty) {
    live.setFinishReason(refreshed.finishReason);
    merged = true;
  }
  if (refreshed.ttftMs != 0) {
    live.ttftMs = refreshed.ttftMs;
  }
  if (refreshed.tokensPerSecond != 0) {
    live.tokensPerSecond = refreshed.tokensPerSecond;
  }
  live.turnDone = false;
  live.completedAt = null;
  return merged || live.elements.isNotEmpty;
}

bool _chatMessageIsOptimisticCompletedAssistant(ChatMessage message) {
  return message.role == MessageRole.assistant &&
      message.turnDone &&
      message.id.trim().isEmpty;
}

void _mergeRefreshedMessagesIntoExistingWindow(
  ChatConversation existing,
  List<ChatMessage> refreshedMessages,
) {
  for (final refreshed in refreshedMessages) {
    final matchIndex = existing.messages.indexWhere(
      (candidate) => _chatMessagesRepresentSameBackendMessage(
        candidate,
        refreshed,
      ),
    );
    if (matchIndex >= 0) {
      final existingMessage = existing.messages[matchIndex];
      if (_chatMessageIsOptimisticCompletedAssistant(existingMessage) &&
          _chatMessagesRepresentSameCompletedAssistantTurn(
            existingMessage,
            refreshed,
          )) {
        existing.messages[matchIndex] = _mergeCompletedAssistantMessages(
          earlier: existingMessage,
          later: refreshed,
        );
        continue;
      }
      if (identical(existingMessage, existing.activeAssistant) &&
          _mergeRefreshedActiveAssistantPreservingLiveOrder(
            live: existingMessage,
            refreshed: refreshed,
          )) {
        continue;
      }
      if (_refreshedMessageWouldDowngradeLiveMessage(
        existingMessage,
        refreshed,
        existing.activeAssistant,
      )) {
        continue;
      }
      existing.messages[matchIndex] = refreshed;
      continue;
    }
    final optimisticCompletedMatchIndex = existing.messages.indexWhere(
      (candidate) =>
          _chatMessageIsOptimisticCompletedAssistant(candidate) &&
          _chatMessagesRepresentSameCompletedAssistantTurn(
            candidate,
            refreshed,
          ),
    );
    if (optimisticCompletedMatchIndex >= 0) {
      existing.messages[optimisticCompletedMatchIndex] =
          _mergeCompletedAssistantMessages(
        earlier: existing.messages[optimisticCompletedMatchIndex],
        later: refreshed,
      );
      continue;
    }
    if (_insertRefreshedUserPromptBeforeSameSeqActiveAssistant(
      existing,
      refreshed,
    )) {
      continue;
    }
    insertChatMessageInDisplayOrder(existing.messages, refreshed);
  }
}

bool _insertRefreshedUserPromptBeforeSameSeqActiveAssistant(
  ChatConversation existing,
  ChatMessage refreshed,
) {
  final activeAssistant = existing.activeAssistant;
  if (refreshed.role != MessageRole.user ||
      refreshed.seq == 0 ||
      activeAssistant == null ||
      activeAssistant.role != MessageRole.assistant ||
      activeAssistant.turnDone ||
      activeAssistant.seq != refreshed.seq) {
    return false;
  }
  if (existing.messages.any(
    (message) => _chatUserMessagesHaveSameDisplayPrompt(message, refreshed),
  )) {
    return true;
  }
  final activeIndex = existing.messages.indexWhere(
    (message) => identical(message, activeAssistant),
  );
  if (activeIndex < 0) {
    return false;
  }
  existing.messages.insert(activeIndex, refreshed);
  return true;
}

ChatMessage? _findMatchingChatMessageInList(
  List<ChatMessage> messages,
  ChatMessage target,
) {
  for (var index = 0; index < messages.length; index += 1) {
    final message = messages[index];
    if (identical(message, target)) {
      return message;
    }
    if (!_chatMessagesRepresentSameBackendMessage(message, target)) {
      continue;
    }
    if (_shouldIgnoreIdlessRunningActiveSeqMatch(
      messages: messages,
      matchIndex: index,
      match: message,
      activeAssistant: target,
    )) {
      continue;
    }
    return message;
  }
  return null;
}

bool _shouldIgnoreIdlessRunningActiveSeqMatch({
  required List<ChatMessage> messages,
  required int matchIndex,
  required ChatMessage match,
  required ChatMessage activeAssistant,
}) {
  if (activeAssistant.role != MessageRole.assistant ||
      activeAssistant.turnDone ||
      activeAssistant.id.trim().isNotEmpty ||
      activeAssistant.seq == 0 ||
      match.role != MessageRole.assistant ||
      match.seq != activeAssistant.seq) {
    return false;
  }
  if (match.id.trim().isNotEmpty && activeAssistant.id == match.id) {
    return false;
  }
  // Some display-state activeTurn payloads carry an event seq, not a persisted
  // assistant message seq. If that id-less running projection collides with an
  // older assistant row and there is a later user prompt, treating the seq as a
  // backend identity reopens/replaces the old tool transcript and leaves the
  // current answer out of order. Only stable ids, or latest-row projection
  // matching, should bind across that boundary.
  return messages.skip(matchIndex + 1).any(
        (message) => message.role == MessageRole.user,
      );
}

void _normalizeIdlessRunningActiveSeqForInsertion(
  List<ChatMessage> messages,
  ChatMessage activeAssistant,
) {
  if (activeAssistant.role != MessageRole.assistant ||
      activeAssistant.turnDone ||
      activeAssistant.id.trim().isNotEmpty ||
      activeAssistant.seq == 0) {
    return;
  }
  final collisionIndex = messages.indexWhere(
    (message) =>
        message.role == MessageRole.assistant &&
        message.seq == activeAssistant.seq,
  );
  if (collisionIndex < 0) {
    return;
  }
  if (messages.skip(collisionIndex + 1).any(
        (message) => message.role == MessageRole.user,
      )) {
    activeAssistant.seq = 0;
  }
}

void _rebindRefreshedActiveAssistant(
  ChatConversation existing,
  ChatMessage? refreshedActiveAssistant,
) {
  if (refreshedActiveAssistant == null) {
    return;
  }
  final existingMatch = _findMatchingChatMessageInList(
    existing.messages,
    refreshedActiveAssistant,
  );
  if (existingMatch != null &&
      identical(existingMatch, existing.activeAssistant) &&
      _mergeRefreshedActiveAssistantPreservingLiveOrder(
        live: existingMatch,
        refreshed: refreshedActiveAssistant,
      )) {
    existing.activeAssistant = existingMatch;
    return;
  }
  if (existingMatch != null &&
      _refreshedMessageWouldDowngradeLiveMessage(
        existingMatch,
        refreshedActiveAssistant,
        existingMatch,
      )) {
    existing.activeAssistant = existingMatch;
    return;
  }
  replaceRefreshedActiveAssistantMessage(existing, refreshedActiveAssistant);
  var reboundAssistant = _findMatchingChatMessageInList(
    existing.messages,
    refreshedActiveAssistant,
  );
  if (reboundAssistant == null) {
    _normalizeIdlessRunningActiveSeqForInsertion(
      existing.messages,
      refreshedActiveAssistant,
    );
    final latestPromptIndex = _findLatestPromptIndexForRunningActiveAssistant(
      existing.messages,
      refreshedActiveAssistant,
    );
    if (latestPromptIndex >= 0) {
      existing.messages.insert(latestPromptIndex + 1, refreshedActiveAssistant);
    } else {
      insertChatMessageInDisplayOrder(
        existing.messages,
        refreshedActiveAssistant,
      );
    }
    reboundAssistant = _findMatchingChatMessageInList(
      existing.messages,
      refreshedActiveAssistant,
    );
  }
  existing.activeAssistant = reboundAssistant ?? refreshedActiveAssistant;
}

int _findLatestPromptIndexForRunningActiveAssistant(
  List<ChatMessage> messages,
  ChatMessage activeAssistant,
) {
  if (activeAssistant.role != MessageRole.assistant ||
      activeAssistant.turnDone) {
    return -1;
  }
  for (var index = messages.length - 1; index >= 0; index--) {
    final candidate = messages[index];
    if (candidate.role != MessageRole.user || candidate.text.trim().isEmpty) {
      continue;
    }
    if (_chatMessagesLookLikeSameRunningTurn(candidate, activeAssistant)) {
      return index;
    }
  }
  return -1;
}

bool _refreshedMessageWouldDowngradeLiveMessage(
  ChatMessage existing,
  ChatMessage refreshed,
  ChatMessage? activeAssistant,
) {
  if (existing.role != MessageRole.assistant ||
      refreshed.role != MessageRole.assistant ||
      activeAssistant == null ||
      !identical(existing, activeAssistant) ||
      existing.turnDone) {
    return false;
  }
  final existingText = existing.text.trim();
  final existingReasoning = existing.reasoningText.trim();
  final refreshedText = refreshed.text.trim();
  final refreshedReasoning = refreshed.reasoningText.trim();
  if (existingText.isNotEmpty && refreshedText.isEmpty) {
    return true;
  }
  if (existingText.isNotEmpty &&
      refreshedText.isNotEmpty &&
      existingText.length > refreshedText.length &&
      existingText.startsWith(refreshedText)) {
    return true;
  }
  if (existingReasoning.isNotEmpty && refreshedReasoning.isEmpty) {
    return true;
  }
  if (existing.tools.length > refreshed.tools.length) {
    return true;
  }
  if (existing.displayElements.length > refreshed.displayElements.length &&
      refreshed.displayElements.isEmpty) {
    return true;
  }
  if (existingText.isEmpty) {
    return false;
  }
  return existingText.length > refreshedText.length;
}

void _adoptBackendMessageIdentity(ChatMessage target, ChatMessage source) {
  if (target.id.trim().isEmpty && source.id.trim().isNotEmpty) {
    target.id = source.id;
  }
  if (target.seq == 0 && source.seq > 0) {
    target.seq = source.seq;
  }
}

bool _chatMessagesRepresentSameOptimisticTurnMessage(
    ChatMessage a, ChatMessage b) {
  if (a.role != b.role) {
    return false;
  }
  final oneIsOptimistic = (a.id.trim().isEmpty && a.seq == 0) ||
      (b.id.trim().isEmpty && b.seq == 0);
  if (!oneIsOptimistic) {
    return false;
  }
  final aText = a.text.trim();
  final bText = b.text.trim();
  final aReasoning = a.reasoningText.trim();
  final bReasoning = b.reasoningText.trim();
  if (a.role == MessageRole.user) {
    return aText.isNotEmpty && aText == bText;
  }
  if (aText.isEmpty && bText.isEmpty) {
    return aReasoning.isNotEmpty && aReasoning == bReasoning;
  }
  return (aText.isNotEmpty &&
          bText.isNotEmpty &&
          (aText == bText ||
              aText.startsWith(bText) ||
              bText.startsWith(aText))) &&
      (aReasoning.isEmpty ||
          bReasoning.isEmpty ||
          aReasoning == bReasoning ||
          aReasoning.startsWith(bReasoning) ||
          bReasoning.startsWith(aReasoning));
}

bool _chatMessagesRepresentSameBackendMessage(ChatMessage a, ChatMessage b) {
  if (identical(a, b)) {
    return true;
  }
  if (a.role != b.role) {
    return false;
  }
  if (a.id.trim().isNotEmpty && b.id.trim().isNotEmpty) {
    return a.id == b.id;
  }
  if (a.seq > 0 && b.seq > 0) {
    if (a.role == MessageRole.assistant) {
      return _sameSeqAssistantRowsRepresentSameLogicalMessage(a, b);
    }
    return a.seq == b.seq;
  }
  return a.role == b.role &&
      a.text.trim() == b.text.trim() &&
      a.reasoningText.trim() == b.reasoningText.trim() &&
      a.startedAt == b.startedAt;
}

bool _refreshedChatWouldDropUserMessages(
  ChatConversation existing,
  ChatConversation refreshed,
) {
  final existingUsers = existing.messages
      .where((message) =>
          message.role == MessageRole.user && message.text.trim().isNotEmpty)
      .toList();
  if (existingUsers.isEmpty) {
    return false;
  }
  final refreshedUsers = refreshed.messages
      .where((message) =>
          message.role == MessageRole.user && message.text.trim().isNotEmpty)
      .toList();
  if (refreshedUsers.length >= existingUsers.length) {
    return false;
  }
  // A bounded/truncated display-state response can legitimately contain only
  // the newest assistant/tool activity while the prompt that caused it sits just
  // outside the retained tail. Treat that as a lossy projection and keep the
  // prompt rows already visible in the active/hydrated chat.
  if (refreshed.hasMoreBefore ||
      (refreshed.totalBackendMessages > 0 &&
          refreshed.messages.length < refreshed.totalBackendMessages)) {
    return true;
  }
  // Running refreshes can arrive before the backend has persisted/emitted the
  // prompt row, especially while switching chats. Assistant-only refreshed state
  // should not erase known user context from the main conversation surface.
  return refreshed.busy || refreshed.activeAssistant != null;
}

bool _chatHasUnpersistedUserPrompt(ChatConversation chat) {
  return chat.messages.any((message) =>
      message.role == MessageRole.user &&
      message.id.isEmpty &&
      message.seq == 0 &&
      message.text.trim().isNotEmpty);
}

bool _chatUserMessagesHaveSameDisplayPrompt(ChatMessage a, ChatMessage b) {
  if (a.role != MessageRole.user || b.role != MessageRole.user) {
    return false;
  }
  final aText = a.text.trim();
  final bText = b.text.trim();
  return aText.isNotEmpty && aText == bText;
}

bool _chatTextBlocksRepresentSameContent(String a, String b) {
  final aKey = _chatTextBlockContentKey(a);
  final bKey = _chatTextBlockContentKey(b);
  if (aKey.isEmpty || bKey.isEmpty) {
    return false;
  }
  return aKey == bKey;
}

String _chatTextBlockContentKey(String text) {
  return _normaliseAssistantTextForDisplay(text)
      .trim()
      .replaceAll(RegExp(r'\s+'), ' ')
      .toLowerCase();
}

bool _sameSeqAssistantRowsRepresentSameLogicalMessage(
  ChatMessage a,
  ChatMessage b,
) {
  if (a.role != MessageRole.assistant ||
      b.role != MessageRole.assistant ||
      a.seq == 0 ||
      a.seq != b.seq) {
    return false;
  }
  final aId = a.id.trim();
  final bId = b.id.trim();
  if (aId.isNotEmpty && bId.isNotEmpty) {
    return aId == bId;
  }

  // The runtime can persist multiple assistant rows for one logical turn with
  // the same backend seq: streamed text, tool/activity blocks, and a final
  // assistant summary can all share the turn boundary. Treating seq alone as a
  // stable row id makes refresh/hydration replace or hide older rows with the
  // current active assistant, which shows duplicate/redundant old assistant
  // blocks after app refresh. Without a stable id, same-seq assistant rows are
  // the same display item only when their visible content is compatible.
  final aTextKey = _chatTextBlockContentKey(a.text);
  final bTextKey = _chatTextBlockContentKey(b.text);
  if (aTextKey.isNotEmpty && bTextKey.isNotEmpty) {
    return aTextKey == bTextKey ||
        aTextKey.startsWith(bTextKey) ||
        bTextKey.startsWith(aTextKey);
  }
  final aReasoningKey = _chatTextBlockContentKey(a.reasoningText);
  final bReasoningKey = _chatTextBlockContentKey(b.reasoningText);
  if (aReasoningKey.isNotEmpty && bReasoningKey.isNotEmpty) {
    return aReasoningKey == bReasoningKey ||
        aReasoningKey.startsWith(bReasoningKey) ||
        bReasoningKey.startsWith(aReasoningKey);
  }
  if (a.tools.isNotEmpty || b.tools.isNotEmpty) {
    return _assistantToolKeySet(a)
        .intersection(_assistantToolKeySet(b))
        .isNotEmpty;
  }
  return false;
}

Set<String> _assistantToolKeySet(ChatMessage message) {
  return message.tools.values
      .map((tool) =>
          tool.id.trim().isNotEmpty ? tool.id.trim() : tool.key.trim())
      .where((key) => key.isNotEmpty)
      .toSet();
}

bool _assistantMessageAlreadyHasTextBlock(
  ChatMessage message,
  String text,
) {
  final textKey = _chatTextBlockContentKey(text);
  if (textKey.isEmpty) {
    return false;
  }
  final messageTextKey = _chatTextBlockContentKey(message.text);
  if (messageTextKey == textKey) {
    return true;
  }
  return message.elements.any(
    (element) =>
        element.kind == ConversationElementKind.text &&
        _chatTextBlockContentKey(element.text) == textKey,
  );
}

void _dedupeOptimisticCompletedTurnMessages(List<ChatMessage> messages) {
  for (var index = messages.length - 1; index >= 0; index -= 1) {
    final message = messages[index];
    if (message.id.trim().isNotEmpty || message.seq != 0) {
      continue;
    }
    final duplicateIndex = messages.indexWhere((candidate) {
      if (identical(candidate, message) || candidate.role != message.role) {
        return false;
      }
      if (message.role == MessageRole.user) {
        return _chatUserMessagesHaveSameDisplayPrompt(candidate, message);
      }
      return _chatMessageIsOptimisticCompletedAssistant(message) &&
          _chatMessagesRepresentSameCompletedAssistantTurn(message, candidate);
    });
    if (duplicateIndex < 0) {
      continue;
    }
    if (message.role == MessageRole.assistant) {
      messages[duplicateIndex] = _mergeCompletedAssistantMessages(
        earlier: message,
        later: messages[duplicateIndex],
      );
    }
    messages.removeAt(index);
  }
}

void _dedupeLocalOnlyUserPromptMessages(List<ChatMessage> messages) {
  final seenPromptTexts = <String>{};
  for (var index = messages.length - 1; index >= 0; index -= 1) {
    final message = messages[index];
    if (message.role != MessageRole.user) {
      continue;
    }
    final text = message.text.trim();
    if (text.isEmpty) {
      continue;
    }
    if (seenPromptTexts.add(text)) {
      continue;
    }
    if (message.id.isEmpty && message.seq == 0) {
      messages.removeAt(index);
    }
  }
}

void _dedupeDuplicateRunningAssistantMessages(
  List<ChatMessage> messages, {
  required ChatMessage? activeAssistant,
}) {
  if (activeAssistant == null || activeAssistant.turnDone) {
    return;
  }
  for (var index = messages.length - 1; index >= 0; index -= 1) {
    final message = messages[index];
    if (identical(message, activeAssistant)) {
      continue;
    }
    if (_chatMessageDuplicatesRunningActiveAssistant(
      message,
      activeAssistant,
    )) {
      _adoptBackendMessageIdentity(activeAssistant, message);
      _mergeAssistantMessageDetails(target: activeAssistant, source: message);
      messages.removeAt(index);
    }
  }
}

void _dedupeDuplicateCompletedAssistantMessages(List<ChatMessage> messages) {
  final seen = <ChatMessage>[];
  for (var index = messages.length - 1; index >= 0; index -= 1) {
    final message = messages[index];
    if (message.role != MessageRole.assistant || !message.turnDone) {
      continue;
    }
    final duplicateIndex = seen.indexWhere(
      (candidate) => _chatMessagesRepresentSameCompletedAssistantTurn(
        message,
        candidate,
      ),
    );
    if (duplicateIndex < 0) {
      seen.add(message);
      continue;
    }
    final duplicate = seen[duplicateIndex];
    final retained = _mergeCompletedAssistantMessages(
      earlier: message,
      later: duplicate,
    );
    if (identical(retained, message)) {
      final retainedIndex =
          messages.indexWhere((item) => identical(item, duplicate));
      if (retainedIndex >= 0) {
        messages[retainedIndex] = retained;
      }
    }
    seen[duplicateIndex] = retained;
    messages.removeAt(index);
  }
}

bool _chatMessagesRepresentSameCompletedAssistantTurn(
  ChatMessage a,
  ChatMessage b,
) {
  if (a.role != MessageRole.assistant || b.role != MessageRole.assistant) {
    return false;
  }
  if (_chatMessagesRepresentSameBackendMessage(a, b)) {
    return true;
  }
  final aId = a.id.trim();
  final bId = b.id.trim();
  if (aId.isNotEmpty && bId.isNotEmpty && aId != bId) {
    return false;
  }
  if (a.seq > 0 && b.seq > 0 && a.seq != b.seq) {
    return false;
  }
  final aWorkforce = a.workforce;
  final bWorkforce = b.workforce;
  if (aWorkforce != null &&
      !aWorkforce.isEmpty &&
      bWorkforce != null &&
      !bWorkforce.isEmpty &&
      _workforcesOverlapForActiveSummaryDedupe(aWorkforce, bWorkforce)) {
    return true;
  }
  final aText = a.text.trim();
  final bText = b.text.trim();
  final aReasoning = a.reasoningText.trim();
  final bReasoning = b.reasoningText.trim();
  if (aText.isNotEmpty && bText.isNotEmpty) {
    return aText == bText || aText.startsWith(bText) || bText.startsWith(aText);
  }
  if (aReasoning.isNotEmpty && bReasoning.isNotEmpty) {
    return aReasoning == bReasoning ||
        aReasoning.startsWith(bReasoning) ||
        bReasoning.startsWith(aReasoning);
  }
  return a.tools.isNotEmpty &&
      b.tools.isNotEmpty &&
      a.tools.keys.toSet().intersection(b.tools.keys.toSet()).isNotEmpty;
}

ChatMessage _mergeCompletedAssistantMessages({
  required ChatMessage earlier,
  required ChatMessage later,
}) {
  final retained = _completedAssistantMessageRetentionScore(earlier) >
          _completedAssistantMessageRetentionScore(later)
      ? earlier
      : later;
  final source = identical(retained, earlier) ? later : earlier;
  _adoptBackendMessageIdentity(retained, source);
  _mergeAssistantMessageDetails(target: retained, source: source);
  retained.turnDone = true;
  retained.completedAt ??= source.completedAt;
  return retained;
}

int _completedAssistantMessageRetentionScore(ChatMessage message) {
  var score = 0;
  if (message.text.trim().isNotEmpty) score += 1000 + message.text.length;
  if (message.reasoningText.trim().isNotEmpty) {
    score += 500 + message.reasoningText.length;
  }
  score += message.tools.length * 50;
  score += message.asks.length * 50;
  score += message.displayElements.length * 10;
  if (message.workforce != null && !message.workforce!.isEmpty) score += 100;
  if (message.id.trim().isNotEmpty) score += 20;
  if (message.seq > 0) score += 20;
  return score;
}

void _mergeAssistantMessageDetails({
  required ChatMessage target,
  required ChatMessage source,
}) {
  final sourceReasoning = source.reasoningText;
  if (sourceReasoning.trim().isNotEmpty &&
      target.reasoningText.trim().isEmpty) {
    target.appendReasoning(sourceReasoning);
  }
  final sourceText = source.text;
  if (sourceText.trim().isNotEmpty && target.text.trim().isEmpty) {
    target.appendText(sourceText);
  }
  for (final tool in source.tools.values.toList()) {
    target.upsertTool(tool);
  }
  for (final ask in source.asks) {
    final alreadyPresent = target.asks.any((existing) =>
        (existing.id.trim().isNotEmpty && existing.id == ask.id) ||
        (existing.question.trim().isNotEmpty &&
            existing.question == ask.question));
    if (!alreadyPresent) {
      target.appendAsk(ask);
    }
  }
  if ((target.workforce == null || target.workforce!.isEmpty) &&
      source.workforce != null &&
      !source.workforce!.isEmpty) {
    target.workforce = source.workforce;
  }
  if (target.finishReason.trim().isEmpty &&
      source.finishReason.trim().isNotEmpty) {
    target.setFinishReason(source.finishReason);
  }
  if (target.ttftMs == 0) target.ttftMs = source.ttftMs;
  if (target.tokensPerSecond == 0) {
    target.tokensPerSecond = source.tokensPerSecond;
  }
}

bool _chatMessageDuplicatesRunningActiveAssistant(
  ChatMessage message,
  ChatMessage activeAssistant,
) {
  if (message.role != MessageRole.assistant ||
      activeAssistant.role != MessageRole.assistant ||
      activeAssistant.turnDone) {
    return false;
  }
  if (_chatMessagesRepresentSameBackendMessage(message, activeAssistant)) {
    return true;
  }
  final messageId = message.id.trim();
  final activeId = activeAssistant.id.trim();
  if (messageId.isNotEmpty && activeId.isNotEmpty && messageId != activeId) {
    return false;
  }
  if (message.seq > 0 &&
      activeAssistant.seq > 0 &&
      message.seq != activeAssistant.seq) {
    return false;
  }
  final messageWorkforce = message.workforce;
  final activeWorkforce = activeAssistant.workforce;
  if (messageWorkforce != null &&
      !messageWorkforce.isEmpty &&
      activeWorkforce != null &&
      !activeWorkforce.isEmpty &&
      _workforcesOverlapForActiveSummaryDedupe(
        messageWorkforce,
        activeWorkforce,
      )) {
    return true;
  }
  if (_chatMessagesRepresentSameRunningStatusBlock(
    message,
    activeAssistant,
  )) {
    return true;
  }
  return _chatMessagesRepresentSameOptimisticTurnMessage(
    message,
    activeAssistant,
  );
}

bool _chatMessagesRepresentSameRunningStatusBlock(
  ChatMessage a,
  ChatMessage b,
) {
  if (a.role != MessageRole.assistant ||
      b.role != MessageRole.assistant ||
      a.turnDone ||
      b.turnDone) {
    return false;
  }

  final aId = a.id.trim();
  final bId = b.id.trim();
  final aSeq = a.seq;
  final bSeq = b.seq;

  // 1. Exact identity matches (ID or Seq) always dedup (merge content)
  if (aId.isNotEmpty && bId.isNotEmpty && aId == bId) {
    return true;
  }
  if (aSeq > 0 && bSeq > 0 && aSeq == bSeq) {
    return true;
  }

  // 2. Overlapping running tools imply same turn
  if (_chatAssistantRunningToolsOverlapForStatusDedupe(a, b)) {
    return true;
  }

  // 3. Handle seq mismatch (event seq vs persisted seq)
  if (aSeq > 0 && bSeq > 0 && aSeq != bSeq) {
    final bothContentFree = !_chatAssistantHasSubstantiveDisplayContent(a) &&
        !_chatAssistantHasSubstantiveDisplayContent(b);
    final bothNarrativeFree = !_chatAssistantHasNarrativeDisplayContent(a) &&
        !_chatAssistantHasNarrativeDisplayContent(b);
    // Display-state activeTurn seqs can be event seqs rather than persisted
    // message seqs. When both running assistant rows are only status/activity
    // placeholders, do not let mismatched id-less seqs prevent deduping: keeping
    // both rows renders duplicate elapsed "Working for ..." blocks when a
    // background-running project or standalone chat is reopened/refreshed.
    final aWorkforce = a.workforce;
    final bWorkforce = b.workforce;
    final bothHaveWorkforce = (aWorkforce != null && !aWorkforce.isEmpty) &&
        (bWorkforce != null && !bWorkforce.isEmpty);
    final hasStableIdentity = aId.isNotEmpty || bId.isNotEmpty;

    // If both are empty "working" placeholders, allow dedup despite seq mismatch.
    // This handles the "reconnection" case where one has seq=0 and the other seq=N.
    if (!hasStableIdentity &&
        bothContentFree &&
        bothNarrativeFree &&
        !bothHaveWorkforce) {
      return true;
    }
    // If one has content and the other doesn't, and they have different seqs,
    // they are likely different messages.
    return false;
  }

  // 4. Fallback for non-seq messages (both seq=0)
  // A running vLLM turn streams <think> reasoning before any answer text, so
  // the id-less live assistant (id='', seq=0) and a persisted/display-state
  // assistant row with overlapping narrative content represent the same turn
  // even without matching id/seq. Reopen background-running chats otherwise
  // render duplicate assistant + turn-activity blocks. Treat prefix/overlap of
  // text or reasoning (one a prefix of the other, the common streaming case) as
  // the same turn before falling back to treating them as distinct.
  if (_chatAssistantHasNarrativeDisplayContent(a) ||
      _chatAssistantHasNarrativeDisplayContent(b)) {
    if (_chatRunningAssistantsShareNarrativeTurn(a, b)) {
      return true;
    }
    return false;
  }

  // 5. Workforce overlap
  final aWorkforce = a.workforce;
  final bWorkforce = b.workforce;
  if (aWorkforce != null &&
      !aWorkforce.isEmpty &&
      bWorkforce != null &&
      !bWorkforce.isEmpty) {
    return _workforcesOverlapForActiveSummaryDedupe(aWorkforce, bWorkforce);
  }

  // 6. Default: empty placeholders with no distinguishing features are the same
  return true;
}

bool _chatAssistantHasNarrativeDisplayContent(ChatMessage message) {
  if (message.text.trim().isNotEmpty ||
      message.reasoningText.trim().isNotEmpty ||
      message.asks.isNotEmpty) {
    return true;
  }
  return message.elements.any((element) {
    switch (element.kind) {
      case ConversationElementKind.text:
      case ConversationElementKind.reasoning:
      case ConversationElementKind.steerPrompt:
        return element.text.trim().isNotEmpty;
      case ConversationElementKind.ask:
        return element.ask != null;
      case ConversationElementKind.tool:
        return false;
    }
  });
}

/// Returns true when two running assistant rows describe the same streaming
/// turn despite lacking a shared stable id/seq. This is the vLLM case where the
/// live assistant (id='', seq=0) carries narrative content that is a prefix of
/// (or equals) the persisted/display-state assistant's content for the same
/// turn, or vice-versa. Without this, reopening a background-running vLLM chat
/// keeps both rows and renders duplicate assistant + turn-activity blocks.
bool _chatRunningAssistantsShareNarrativeTurn(ChatMessage a, ChatMessage b) {
  if (a.role != MessageRole.assistant ||
      b.role != MessageRole.assistant ||
      a.turnDone ||
      b.turnDone) {
    return false;
  }
  final aText = a.text.trim();
  final bText = b.text.trim();
  final aReasoning = a.reasoningText.trim();
  final bReasoning = b.reasoningText.trim();
  final textOverlaps = aText.isNotEmpty &&
      bText.isNotEmpty &&
      (aText == bText || aText.startsWith(bText) || bText.startsWith(aText));
  final reasoningOverlaps = aReasoning.isNotEmpty &&
      bReasoning.isNotEmpty &&
      (aReasoning == bReasoning ||
          aReasoning.startsWith(bReasoning) ||
          bReasoning.startsWith(aReasoning));
  if (textOverlaps || reasoningOverlaps) {
    return true;
  }
  // Overlapping running tool calls (same name + input) also imply the same turn.
  if (_chatAssistantRunningToolsOverlapForStatusDedupe(a, b)) {
    return true;
  }
  return false;
}

bool _chatAssistantRunningToolsOverlapForStatusDedupe(
  ChatMessage a,
  ChatMessage b,
) {
  if (a.tools.isEmpty || b.tools.isEmpty) {
    return false;
  }
  for (final left in a.tools.values.toList()) {
    if (!left.running) {
      continue;
    }
    for (final right in b.tools.values.toList()) {
      if (!right.running) {
        continue;
      }
      final leftId = left.id.trim();
      final rightId = right.id.trim();
      if (leftId.isNotEmpty && leftId == rightId) {
        return true;
      }
      if (left.key.trim().isNotEmpty && left.key == right.key) {
        return true;
      }
      // Exact string match on name + input.
      if (left.name.trim().isNotEmpty &&
          left.name.trim() == right.name.trim() &&
          left.input.trim() == right.input.trim()) {
        return true;
      }
      // Name match with JSON input – normalize whitespace for comparison.
      if (left.name.trim().isNotEmpty &&
          left.name.trim() == right.name.trim() &&
          _inputsMatch(left.input.trim(), right.input.trim())) {
        return true;
      }
    }
  }
  return false;
}

/// Returns true when [a] and [b] describe the same JSON value despite
/// formatting differences (whitespace, key order, indentation, trailing
/// commas). This is a lightweight normalisation that works for most tool
/// input payloads without pulling in a full JSON parser.
bool _inputsMatch(String a, String b) {
  final aClean = _normalizeJsonForComparison(a);
  final bClean = _normalizeJsonForComparison(b);
  return aClean != null && bClean != null && aClean == bClean;
}

/// Strip all whitespace outside of string literals and compare the resulting
/// token stream.  This handles differences like:
///   - `{"a":1,"b":2}` vs `{"b": 2, "a": 1}` (key order)
///   - `{"a": 1}` vs `{"a":1}` (spacing)
///   - Multi-line pretty-printed vs single-line compact
String? _normalizeJsonForComparison(String json) {
  try {
    // Parse to a tree and re-encode – this canonicalises key order and
    // whitespace automatically.  We keep it simple: strip all whitespace
    // from the encoded value for the comparison.
    final parsed = jsonDecode(json);
    // Re-encode to a canonical string (dart:convert produces deterministic
    // key order and compact whitespace).
    final canonical = jsonEncode(parsed);
    return canonical;
  } catch (_) {
    return null;
  }
}

bool _chatAssistantHasSubstantiveDisplayContent(ChatMessage message) {
  if (message.text.trim().isNotEmpty ||
      message.reasoningText.trim().isNotEmpty ||
      message.tools.isNotEmpty ||
      message.asks.isNotEmpty) {
    return true;
  }
  return message.elements.any((element) {
    switch (element.kind) {
      case ConversationElementKind.text:
      case ConversationElementKind.reasoning:
        return element.text.trim().isNotEmpty;
      case ConversationElementKind.tool:
        return element.tool != null;
      case ConversationElementKind.ask:
        return element.ask != null;
      case ConversationElementKind.steerPrompt:
        return element.text.trim().isNotEmpty;
    }
  });
}

void applyChatHydrationFailureState(ChatConversation chat, String error) {
  final message = error.trim();
  final failureMessage =
      message.isEmpty ? 'Unable to load chat history.' : message;
  chat.hydrationError = failureMessage;

  final hasTranscript = chat.messages.any((message) {
    if (message.text.trim().isNotEmpty ||
        message.reasoningText.trim().isNotEmpty ||
        message.tools.isNotEmpty ||
        message.asks.isNotEmpty) {
      return true;
    }
    return message.elements.any((element) {
      switch (element.kind) {
        case ConversationElementKind.text:
        case ConversationElementKind.reasoning:
        case ConversationElementKind.steerPrompt:
          return element.text.trim().isNotEmpty;
        case ConversationElementKind.tool:
          return element.tool != null;
        case ConversationElementKind.ask:
          return element.ask != null;
      }
    });
  });
  if (hasTranscript) {
    if (chat.activeAssistant == null) {
      chat.status = chatHydrationFailedStatus;
    }
    return;
  }

  chat
    ..busy = false
    ..status = chatHydrationFailedStatus
    ..activeAssistant = null;
  chat.messages
    ..clear()
    ..add(ChatMessage.assistant('chat load failed: $failureMessage'));
}

void markConversationRuntimeIdle(
  ChatConversation chat, {
  String status = 'ready',
}) {
  chat
    ..busy = false
    ..status = status
    ..activeTurnSubscription = null
    ..activeTurnDone = null
    ..activeInput = ''
    ..stopRequested = false;
  _markIncompleteAssistantMessagesDone(chat);
  _dedupeDuplicateCompletedAssistantMessages(chat.messages);
  for (var i = 0; i < chat.toolFeed.length; i += 1) {
    final tool = chat.toolFeed[i];
    if (tool.running) {
      chat.toolFeed[i] = tool.copyWith(running: false);
    }
  }
  chat.activeAssistant = null;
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

void _replaceChatMessageInDisplayOrder(
  List<ChatMessage> messages,
  int index,
  ChatMessage replacement,
) {
  if (replacement.seq == 0) {
    messages[index] = replacement;
    return;
  }
  messages.removeAt(index);
  insertChatMessageInDisplayOrder(messages, replacement);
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
      _replaceChatMessageInDisplayOrder(
        chat.messages,
        refreshedIndex,
        activeAssistant,
      );
      return;
    }
  }
  final backendMatchIndex = chat.messages.indexWhere(
    (message) => _chatMessagesRepresentSameBackendMessage(
      message,
      activeAssistant,
    ),
  );
  if (backendMatchIndex >= 0 &&
      !_shouldIgnoreIdlessRunningActiveSeqMatch(
        messages: chat.messages,
        matchIndex: backendMatchIndex,
        match: chat.messages[backendMatchIndex],
        activeAssistant: activeAssistant,
      )) {
    final backendMatch = chat.messages[backendMatchIndex];
    if (backendMatch.role == MessageRole.assistant &&
        activeAssistant.role == MessageRole.assistant &&
        !activeAssistant.turnDone) {
      _adoptBackendMessageIdentity(activeAssistant, backendMatch);
      _mergeRefreshedActiveAssistantPreservingLiveOrder(
        live: activeAssistant,
        refreshed: backendMatch,
      );
    }
    _replaceChatMessageInDisplayOrder(
      chat.messages,
      backendMatchIndex,
      activeAssistant,
    );
    return;
  }
  for (var index = chat.messages.length - 1; index >= 0; index--) {
    final message = chat.messages[index];
    if (message.role == MessageRole.assistant && !message.turnDone) {
      if (activeAssistant.role == MessageRole.assistant &&
          (_chatMessagesRepresentSameBackendMessage(message, activeAssistant) ||
              _chatMessagesRepresentSameOptimisticTurnMessage(
                message,
                activeAssistant,
              ) ||
              _chatMessagesRepresentSameRunningStatusBlock(
                message,
                activeAssistant,
              ))) {
        _adoptBackendMessageIdentity(activeAssistant, message);
        _mergeAssistantMessageDetails(target: activeAssistant, source: message);
      }
      _replaceChatMessageInDisplayOrder(
        chat.messages,
        index,
        activeAssistant,
      );
      return;
    }
  }
  _normalizeIdlessRunningActiveSeqForInsertion(
    chat.messages,
    activeAssistant,
  );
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
  if (chat.busy || chat.hasLiveWork || chat.activeAssistant != null) {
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
