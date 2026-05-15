import 'package:flutter/foundation.dart';

import 'runtime_models.dart';

@immutable
class ChatPerformanceSnapshot {
  const ChatPerformanceSnapshot({
    required this.activeChatId,
    required this.messageCount,
    required this.userMessageCount,
    required this.assistantMessageCount,
    required this.totalRetainedTextChars,
    required this.activeAssistantTextChars,
    required this.queuedInputCount,
    required this.busy,
    required this.pendingStreamTextChars,
    required this.hydratedConversationCount,
    required this.cachedSummaryCount,
  });

  const ChatPerformanceSnapshot.empty({
    required this.activeChatId,
    this.hydratedConversationCount = 0,
    this.cachedSummaryCount = 0,
  })  : messageCount = 0,
        userMessageCount = 0,
        assistantMessageCount = 0,
        totalRetainedTextChars = 0,
        activeAssistantTextChars = 0,
        queuedInputCount = 0,
        busy = false,
        pendingStreamTextChars = 0;

  factory ChatPerformanceSnapshot.fromChat(
    ChatConversation chat, {
    int pendingStreamTextChars = 0,
    int hydratedConversationCount = 0,
    int cachedSummaryCount = 0,
  }) {
    var userMessages = 0;
    var assistantMessages = 0;
    var totalTextChars = 0;
    for (final message in chat.messages) {
      totalTextChars += message.text.length;
      switch (message.role) {
        case MessageRole.user:
          userMessages += 1;
          break;
        case MessageRole.assistant:
          assistantMessages += 1;
          break;
      }
    }
    return ChatPerformanceSnapshot(
      activeChatId: chat.id,
      messageCount: chat.messages.length,
      userMessageCount: userMessages,
      assistantMessageCount: assistantMessages,
      totalRetainedTextChars: totalTextChars,
      activeAssistantTextChars: chat.activeAssistant?.text.length ?? 0,
      queuedInputCount: chat.queuedInputs.length,
      busy: chat.busy,
      pendingStreamTextChars: pendingStreamTextChars,
      hydratedConversationCount: hydratedConversationCount,
      cachedSummaryCount: cachedSummaryCount,
    );
  }

  final String activeChatId;
  final int messageCount;
  final int userMessageCount;
  final int assistantMessageCount;
  final int totalRetainedTextChars;
  final int activeAssistantTextChars;
  final int queuedInputCount;
  final bool busy;
  final int pendingStreamTextChars;
  final int hydratedConversationCount;
  final int cachedSummaryCount;

  Map<String, Object> toLogFields() {
    return {
      'activeChatId': activeChatId,
      'messageCount': messageCount,
      'userMessageCount': userMessageCount,
      'assistantMessageCount': assistantMessageCount,
      'totalRetainedTextChars': totalRetainedTextChars,
      'activeAssistantTextChars': activeAssistantTextChars,
      'queuedInputCount': queuedInputCount,
      'busy': busy,
      'pendingStreamTextChars': pendingStreamTextChars,
      'hydratedConversationCount': hydratedConversationCount,
      'cachedSummaryCount': cachedSummaryCount,
    };
  }

  @override
  String toString() => toLogFields().toString();
}

@immutable
class ChatPerformanceCounters {
  const ChatPerformanceCounters({
    this.homeBuilds = 0,
    this.conversationSurfaceBuilds = 0,
    this.messageBuilds = 0,
    this.activeConversationRevisions = 0,
    this.streamTextFlushes = 0,
    this.scrollToBottomRequests = 0,
    this.skippedScrollToBottomRequests = 0,
  });

  final int homeBuilds;
  final int conversationSurfaceBuilds;
  final int messageBuilds;
  final int activeConversationRevisions;
  final int streamTextFlushes;
  final int scrollToBottomRequests;
  final int skippedScrollToBottomRequests;

  ChatPerformanceCounters copyWith({
    int? homeBuilds,
    int? conversationSurfaceBuilds,
    int? messageBuilds,
    int? activeConversationRevisions,
    int? streamTextFlushes,
    int? scrollToBottomRequests,
    int? skippedScrollToBottomRequests,
  }) {
    return ChatPerformanceCounters(
      homeBuilds: homeBuilds ?? this.homeBuilds,
      conversationSurfaceBuilds:
          conversationSurfaceBuilds ?? this.conversationSurfaceBuilds,
      messageBuilds: messageBuilds ?? this.messageBuilds,
      activeConversationRevisions:
          activeConversationRevisions ?? this.activeConversationRevisions,
      streamTextFlushes: streamTextFlushes ?? this.streamTextFlushes,
      scrollToBottomRequests:
          scrollToBottomRequests ?? this.scrollToBottomRequests,
      skippedScrollToBottomRequests:
          skippedScrollToBottomRequests ?? this.skippedScrollToBottomRequests,
    );
  }

  Map<String, int> toLogFields() {
    return {
      'homeBuilds': homeBuilds,
      'conversationSurfaceBuilds': conversationSurfaceBuilds,
      'messageBuilds': messageBuilds,
      'activeConversationRevisions': activeConversationRevisions,
      'streamTextFlushes': streamTextFlushes,
      'scrollToBottomRequests': scrollToBottomRequests,
      'skippedScrollToBottomRequests': skippedScrollToBottomRequests,
    };
  }
}

typedef ChatPerformanceLogSink = void Function(String message);

class ChatPerformanceProbe {
  ChatPerformanceProbe({
    bool? enabled,
    ChatPerformanceLogSink? logSink,
    this.logEvery = 50,
  })  : enabled = enabled ?? chatPerformanceDiagnosticsEnabled,
        _logSink = logSink ?? debugPrint;

  final bool enabled;
  final ChatPerformanceLogSink _logSink;
  final int logEvery;

  ChatPerformanceCounters counters = const ChatPerformanceCounters();
  ChatPerformanceSnapshot? lastSnapshot;

  void recordHomeBuild() {
    if (!enabled) {
      return;
    }
    counters = counters.copyWith(homeBuilds: counters.homeBuilds + 1);
    _logCounterIfDue('homeBuild', counters.homeBuilds);
  }

  void recordConversationSurfaceBuild({required int messageCount}) {
    if (!enabled) {
      return;
    }
    counters = counters.copyWith(
      conversationSurfaceBuilds: counters.conversationSurfaceBuilds + 1,
    );
    _logCounterIfDue(
      'conversationSurfaceBuild messages=$messageCount',
      counters.conversationSurfaceBuilds,
    );
  }

  void recordMessageBuild({
    required MessageRole role,
    required int index,
    required bool visible,
  }) {
    if (!enabled) {
      return;
    }
    counters = counters.copyWith(messageBuilds: counters.messageBuilds + 1);
    _logCounterIfDue(
      'messageBuild role=${role.name} index=$index visible=$visible',
      counters.messageBuilds,
    );
  }

  void recordActiveConversationRevision() {
    if (!enabled) {
      return;
    }
    counters = counters.copyWith(
      activeConversationRevisions: counters.activeConversationRevisions + 1,
    );
    _logCounterIfDue(
      'activeConversationRevision',
      counters.activeConversationRevisions,
    );
  }

  void recordStreamTextFlush(ChatPerformanceSnapshot snapshot) {
    if (!enabled) {
      return;
    }
    lastSnapshot = snapshot;
    counters =
        counters.copyWith(streamTextFlushes: counters.streamTextFlushes + 1);
    _logCounterIfDue(
      'streamTextFlush snapshot=${snapshot.toLogFields()}',
      counters.streamTextFlushes,
    );
  }

  void recordScrollToBottom({
    required bool immediate,
    required bool scheduledAlready,
  }) {
    if (!enabled) {
      return;
    }
    counters = counters.copyWith(
      scrollToBottomRequests: counters.scrollToBottomRequests + 1,
      skippedScrollToBottomRequests: scheduledAlready
          ? counters.skippedScrollToBottomRequests + 1
          : counters.skippedScrollToBottomRequests,
    );
    _logCounterIfDue(
      'scrollToBottom immediate=$immediate scheduledAlready=$scheduledAlready',
      counters.scrollToBottomRequests,
    );
  }

  void emitCheckpoint(String label, ChatPerformanceSnapshot snapshot) {
    if (!enabled) {
      return;
    }
    lastSnapshot = snapshot;
    _log('checkpoint:$label snapshot=${snapshot.toLogFields()} '
        'counters=${counters.toLogFields()}');
  }

  void _logCounterIfDue(String event, int count) {
    final interval = logEvery <= 0 ? 1 : logEvery;
    if (count == 1 || count % interval == 0) {
      _log('$event count=$count counters=${counters.toLogFields()}');
    }
  }

  void _log(String message) {
    _logSink('[chat_perf] $message');
  }
}

bool get chatPerformanceDiagnosticsEnabled =>
    const bool.fromEnvironment('TASTECODE_CHAT_PERF') &&
    (kDebugMode || kProfileMode);
