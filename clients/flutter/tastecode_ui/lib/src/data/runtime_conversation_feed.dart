// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of 'runtime_models.dart';

enum ConversationFeedItemKind {
  userMessage,
  assistantMessage,
  status,
  error,
}

class ConversationFeedItem {
  ConversationFeedItem.message({
    required this.conversationId,
    required ChatMessage message,
  })  : id = stableConversationFeedMessageId(message),
        kind = message.role == MessageRole.user
            ? ConversationFeedItemKind.userMessage
            : ConversationFeedItemKind.assistantMessage,
        orderSeq = message.seq,
        orderTime = message.startedAt,
        message = message,
        statusText = '',
        errorText = '';

  const ConversationFeedItem.status({
    required this.id,
    required this.conversationId,
    required this.orderTime,
    required this.statusText,
    this.orderSeq = 0,
  })  : kind = ConversationFeedItemKind.status,
        message = null,
        errorText = '';

  const ConversationFeedItem.error({
    required this.id,
    required this.conversationId,
    required this.orderTime,
    required this.errorText,
    this.orderSeq = 0,
  })  : kind = ConversationFeedItemKind.error,
        message = null,
        statusText = '';

  final String id;
  final String conversationId;
  final ConversationFeedItemKind kind;
  final int orderSeq;
  final DateTime orderTime;
  final ChatMessage? message;
  final String statusText;
  final String errorText;

  ConversationFeedItem replacingMessage(ChatMessage next) {
    return ConversationFeedItem.message(
      conversationId: conversationId,
      message: next,
    );
  }
}

class ConversationFeedPage {
  const ConversationFeedPage({
    required this.conversationId,
    required this.items,
    this.olderCursor = '',
    this.hasOlder = false,
  });

  factory ConversationFeedPage.messages({
    required String conversationId,
    required List<ChatMessage> messages,
    String olderCursor = '',
    bool hasOlder = false,
  }) {
    return ConversationFeedPage(
      conversationId: conversationId,
      items: messages
          .map((message) => ConversationFeedItem.message(
                conversationId: conversationId,
                message: message,
              ))
          .toList(growable: false),
      olderCursor: olderCursor,
      hasOlder: hasOlder,
    );
  }

  final String conversationId;
  final List<ConversationFeedItem> items;
  final String olderCursor;
  final bool hasOlder;
}

class ConversationFeedState {
  ConversationFeedState({
    List<ConversationFeedItem> items = const [],
    this.hasOlder = false,
    this.olderCursor = '',
    this.loadingNewest = false,
    this.loadingOlder = false,
    this.newestError = '',
    this.olderError = '',
    this.liveConnected = false,
    this.reconnecting = false,
  }) : items = List<ConversationFeedItem>.of(items);

  final List<ConversationFeedItem> items;
  bool hasOlder;
  String olderCursor;
  bool loadingNewest;
  bool loadingOlder;
  String newestError;
  String olderError;
  bool liveConnected;
  bool reconnecting;
}

class ConversationFeedController {
  ConversationFeedController({required this.conversationId});

  final String conversationId;
  final ConversationFeedState state = ConversationFeedState();
  final Map<String, ConversationFeedItem> _byId =
      <String, ConversationFeedItem>{};

  List<ChatMessage> get visibleMessages => state.items
      .map((item) => item.message)
      .whereType<ChatMessage>()
      .toList(growable: false);

  void clear() {
    state.items.clear();
    _byId.clear();
    state.hasOlder = false;
    state.olderCursor = '';
    state.loadingNewest = false;
    state.loadingOlder = false;
    state.newestError = '';
    state.olderError = '';
    state.liveConnected = false;
    state.reconnecting = false;
  }

  void mergeNewestPage(ConversationFeedPage page) {
    _mergeItems(page.items);
    state.hasOlder = page.hasOlder;
    state.olderCursor = page.olderCursor;
    state.newestError = '';
  }

  void mergeOlderPage(ConversationFeedPage page) {
    _mergeItems(page.items, prependNewItems: true);
    state.hasOlder = page.hasOlder;
    state.olderCursor = page.olderCursor;
    state.olderError = '';
  }

  void mergeLiveMessage(ChatMessage message) {
    _mergeItems(<ConversationFeedItem>[
      ConversationFeedItem.message(
        conversationId: conversationId,
        message: message,
      ),
    ]);
  }

  void mergeFinalizedMessage(
    ChatMessage message, {
    String replacesId = '',
  }) {
    final replacement = ConversationFeedItem.message(
      conversationId: conversationId,
      message: message,
    );
    final oldId = replacesId.trim().isEmpty
        ? stableConversationFeedMessageId(message)
        : 'message:${message.role.name}:${replacesId.trim()}';
    if (_byId.containsKey(oldId)) {
      _byId.remove(oldId);
      state.items.removeWhere((item) => item.id == oldId);
    }
    _mergeItems(<ConversationFeedItem>[replacement]);
  }

  void _mergeItems(
    List<ConversationFeedItem> incoming, {
    bool prependNewItems = false,
  }) {
    final newItems = <ConversationFeedItem>[];
    for (final item in incoming) {
      final existing = _byId[item.id];
      if (existing == null) {
        _byId[item.id] = item;
        if (prependNewItems) {
          newItems.add(item);
        } else {
          state.items.add(item);
        }
        continue;
      }
      final index =
          state.items.indexWhere((candidate) => candidate.id == item.id);
      _byId[item.id] = item;
      if (index >= 0) {
        state.items[index] = item;
      }
    }
    if (newItems.isNotEmpty) {
      state.items.insertAll(0, newItems);
    }
    _sortStateItemsForDisplay();
  }

  void _sortStateItemsForDisplayPreservingEqualSeqTranscriptOrder() {
    if (state.items.length < 2) {
      return;
    }
    final indexed = state.items
        .asMap()
        .entries
        .map((entry) => (index: entry.key, item: entry.value))
        .toList();
    indexed.sort((leftEntry, rightEntry) {
      final left = leftEntry.item;
      final right = rightEntry.item;
      if (left.orderSeq > 0 &&
          right.orderSeq > 0 &&
          left.orderSeq != right.orderSeq) {
        return left.orderSeq.compareTo(right.orderSeq);
      }
      if (left.orderSeq > 0 &&
          right.orderSeq > 0 &&
          left.orderSeq == right.orderSeq) {
        // vLLM/materialized history can persist several rows for one logical
        // assistant turn with the same backend sequence (tool-call activity,
        // tool result activity, final assistant text). Preserve the transcript
        // order the backend/page/live merge supplied for equal seq rows instead
        // of falling through to timestamp/id sorting, which can move the final
        // assistant row ahead of its activity and make the UI look non-
        // chronological or duplicated.
        return leftEntry.index.compareTo(rightEntry.index);
      }
      final compared = compareConversationFeedItems(left, right);
      if (compared != 0) {
        return compared;
      }
      return leftEntry.index.compareTo(rightEntry.index);
    });
    state.items
      ..clear()
      ..addAll(indexed.map((entry) => entry.item));
  }

  void _sortStateItemsForDisplayByChronologyPreservingEqualRows() {
    if (state.items.length < 2) {
      return;
    }
    final indexed = state.items
        .asMap()
        .entries
        .map((entry) => (index: entry.key, item: entry.value))
        .toList();
    indexed.sort((leftEntry, rightEntry) {
      final left = leftEntry.item;
      final right = rightEntry.item;
      final leftMessage = left.message;
      final rightMessage = right.message;
      if (leftMessage != null &&
          rightMessage != null &&
          leftMessage.hasChronologyTimestamp &&
          rightMessage.hasChronologyTimestamp &&
          left.orderTime != right.orderTime) {
        return left.orderTime.compareTo(right.orderTime);
      }
      if (left.orderSeq > 0 &&
          right.orderSeq > 0 &&
          left.orderSeq != right.orderSeq) {
        return left.orderSeq.compareTo(right.orderSeq);
      }
      final kind = _conversationFeedKindPriority(left.kind)
          .compareTo(_conversationFeedKindPriority(right.kind));
      if (kind != 0) {
        return kind;
      }
      return leftEntry.index.compareTo(rightEntry.index);
    });
    state.items
      ..clear()
      ..addAll(indexed.map((entry) => entry.item));
  }

  void _sortStateItemsForDisplay() {
    if (state.items.length < 2) {
      return;
    }
    final messageItems = state.items
        .where((item) => item.message != null)
        .toList(growable: false);
    final hasSequencedMessage = messageItems.any((item) => item.orderSeq > 0);
    final hasUnsequencedMessage =
        messageItems.any((item) => item.orderSeq <= 0);
    final mixedMessageSequencing = hasSequencedMessage && hasUnsequencedMessage;
    final allMessagesHaveChronologyTimestamp = messageItems.every(
      (item) => item.message?.hasChronologyTimestamp == true,
    );

    if (!mixedMessageSequencing) {
      _sortStateItemsForDisplayPreservingEqualSeqTranscriptOrder();
      return;
    }

    if (allMessagesHaveChronologyTimestamp) {
      _sortStateItemsForDisplayByChronologyPreservingEqualRows();
      return;
    }

    // Mixed backend seq + legacy/unsequenced history is unsafe to globally sort
    // by timestamps: legacy user rows can carry storage-write timestamps that
    // are later than the assistant reply, which renders reply -> prompt. Keep
    // the current transcript/page order, with the same narrow repair used by
    // ChatConversation normalization for the known adjacent assistant/user
    // inversion shape.
    _repairMixedSequencingAssistantUserInversions(state.items);
  }
}

void _repairMixedSequencingAssistantUserInversions(
  List<ConversationFeedItem> items,
) {
  for (var index = 0; index < items.length - 1; index++) {
    final assistantItem = items[index];
    final userItem = items[index + 1];
    final assistant = assistantItem.message;
    final user = userItem.message;
    final previous = index == 0 ? null : items[index - 1].message;
    if (assistant == null || user == null) {
      continue;
    }
    if (_chatMessagesAreRepairableAssistantUserInversion(
      assistant,
      user,
      previous: previous,
    )) {
      items[index] = userItem;
      items[index + 1] = assistantItem;
      if (index > 0) {
        index -= 2;
      }
    }
  }
}

String stableConversationFeedMessageId(ChatMessage message) {
  final id = message.id.trim();
  if (id.isNotEmpty) {
    return 'message:${message.role.name}:$id';
  }
  final seq = message.seq;
  if (seq > 0) {
    if (message.role == MessageRole.assistant) {
      final textKey = _chatTextBlockContentKey(message.text);
      final reasoningKey = _chatTextBlockContentKey(message.reasoningText);
      final toolKey = _assistantToolKeySet(message).join('|');
      final suffix = textKey.isNotEmpty
          ? _boundedConversationFeedContentKey(textKey)
          : reasoningKey.isNotEmpty
              ? 'reasoning:${_boundedConversationFeedContentKey(reasoningKey)}'
              : toolKey.isNotEmpty
                  ? 'tool:${_boundedConversationFeedContentKey(toolKey)}'
                  : 'empty:${message.startedAt.microsecondsSinceEpoch}';
      return 'message:${message.role.name}:seq:$seq:$suffix';
    }
    return 'message:${message.role.name}:seq:$seq';
  }
  return 'message:local:${message.role.name}:${message.startedAt.microsecondsSinceEpoch}:${identityHashCode(message)}';
}

int compareConversationFeedItems(
  ConversationFeedItem a,
  ConversationFeedItem b,
) {
  if (a.orderSeq > 0 && b.orderSeq > 0 && a.orderSeq != b.orderSeq) {
    return a.orderSeq.compareTo(b.orderSeq);
  }
  final time = a.orderTime.compareTo(b.orderTime);
  if (time != 0) {
    return time;
  }
  final kind = _conversationFeedKindPriority(a.kind)
      .compareTo(_conversationFeedKindPriority(b.kind));
  if (kind != 0) {
    return kind;
  }
  return a.id.compareTo(b.id);
}

String _boundedConversationFeedContentKey(String value) {
  if (value.isEmpty) {
    return '';
  }
  const edgeLength = 96;
  if (value.length <= edgeLength * 2) {
    return value;
  }
  final head = value.substring(0, edgeLength);
  final tail = value.substring(value.length - edgeLength);
  return '$head…$tail:${value.length}:${_stableConversationFeedHash(value)}';
}

String _stableConversationFeedHash(String value) {
  var hash = 0;
  for (var index = 0; index < value.length; index += 1) {
    hash = ((hash * 31) + value.codeUnitAt(index)) & 0x1fffffff;
  }
  return hash.toRadixString(16);
}

int _conversationFeedKindPriority(ConversationFeedItemKind kind) {
  switch (kind) {
    case ConversationFeedItemKind.userMessage:
      return 0;
    case ConversationFeedItemKind.assistantMessage:
      return 1;
    case ConversationFeedItemKind.status:
      return 2;
    case ConversationFeedItemKind.error:
      return 3;
  }
}
