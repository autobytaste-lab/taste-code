// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
import 'dart:async';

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
    required this.visibleMessageCountEstimate,
    required this.markdownBlockCountEstimate,
  });

  const ChatPerformanceSnapshot.empty({
    required this.activeChatId,
    this.hydratedConversationCount = 0,
    this.cachedSummaryCount = 0,
    this.visibleMessageCountEstimate = 0,
    this.markdownBlockCountEstimate = 0,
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
    int visibleMessageCountEstimate = 0,
    int markdownBlockCountEstimate = 0,
  }) {
    final messageCount = chat.messages.length;
    var userMessages = 0;
    var assistantMessages = 0;
    var sampledTextChars = 0;
    // Hot-path governor sampling must stay bounded during long turns. Exact
    // totals are not needed for pressure decisions; extrapolating from the
    // recent retained window prevents every streaming chunk from walking the
    // full transcript.
    const sampleLimit = 80;
    final sampleStart =
        messageCount > sampleLimit ? messageCount - sampleLimit : 0;
    for (var i = sampleStart; i < messageCount; i += 1) {
      final message = chat.messages[i];
      sampledTextChars += message.textLength;
      switch (message.role) {
        case MessageRole.user:
          userMessages += 1;
          break;
        case MessageRole.assistant:
          assistantMessages += 1;
          break;
      }
    }
    if (sampleStart > 0) {
      final scale = messageCount / sampleLimit;
      userMessages = (userMessages * scale).round();
      assistantMessages = (assistantMessages * scale).round();
      sampledTextChars = (sampledTextChars * scale).round();
    }
    final estimatedVisibleMessages = visibleMessageCountEstimate > 0
        ? visibleMessageCountEstimate
        : _estimateVisibleMessagePressure(chat);
    final estimatedMarkdownBlocks = markdownBlockCountEstimate > 0
        ? markdownBlockCountEstimate
        : _estimateMarkdownBlockPressure(chat);

    return ChatPerformanceSnapshot(
      activeChatId: chat.id,
      messageCount: messageCount,
      userMessageCount: userMessages,
      assistantMessageCount: assistantMessages,
      totalRetainedTextChars: sampledTextChars,
      activeAssistantTextChars: chat.activeAssistant?.textLength ?? 0,
      queuedInputCount: chat.queuedInputs.length,
      busy: chat.busy,
      pendingStreamTextChars: pendingStreamTextChars,
      hydratedConversationCount: hydratedConversationCount,
      cachedSummaryCount: cachedSummaryCount,
      visibleMessageCountEstimate: estimatedVisibleMessages,
      markdownBlockCountEstimate: estimatedMarkdownBlocks,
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
  final int visibleMessageCountEstimate;
  final int markdownBlockCountEstimate;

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
      'visibleMessageCountEstimate': visibleMessageCountEstimate,
      'markdownBlockCountEstimate': markdownBlockCountEstimate,
    };
  }

  @override
  String toString() => toLogFields().toString();
}

@immutable
class TasteCodeUiResourceSnapshot {
  const TasteCodeUiResourceSnapshot({
    required this.timestamp,
    required this.reason,
    required this.platform,
    required this.elapsedSeconds,
    required this.frames,
    required this.fps,
    required this.slowFrames16ms,
    required this.slowFrames33ms,
    required this.slowFrames100ms,
    required this.worstFrameMs,
    required this.worstBuildMs,
    required this.worstRasterMs,
    required this.homeBuildsDelta,
    required this.conversationBuildsDelta,
    required this.messageBuildsDelta,
    required this.summaryRevisionsDelta,
    required this.activeTurnRevisionsDelta,
    required this.streamFlushesDelta,
    required this.chatEventsDelta,
    required this.activeTimers,
    required this.workforceSubscriptions,
    required this.workforceReconnectTimers,
    required this.hydratingChats,
    required this.pendingAssistantBuffers,
    required this.chats,
    required this.memoryRssBytes,
    required this.snapshot,
  });

  final DateTime timestamp;
  final String reason;
  final String platform;
  final double elapsedSeconds;
  final int frames;
  final double fps;
  final int slowFrames16ms;
  final int slowFrames33ms;
  final int slowFrames100ms;
  final int worstFrameMs;
  final int worstBuildMs;
  final int worstRasterMs;
  final int homeBuildsDelta;
  final int conversationBuildsDelta;
  final int messageBuildsDelta;
  final int summaryRevisionsDelta;
  final int activeTurnRevisionsDelta;
  final int streamFlushesDelta;
  final int chatEventsDelta;
  final List<String> activeTimers;
  final int workforceSubscriptions;
  final int workforceReconnectTimers;
  final int hydratingChats;
  final int pendingAssistantBuffers;
  final int chats;
  final int? memoryRssBytes;
  final ChatPerformanceSnapshot snapshot;

  double get slowFrame16Rate => frames == 0 ? 0 : slowFrames16ms / frames;
  double get slowFrame33Rate => frames == 0 ? 0 : slowFrames33ms / frames;
  double get slowFrame100Rate => frames == 0 ? 0 : slowFrames100ms / frames;

  int get memoryRssMiB =>
      memoryRssBytes == null ? 0 : (memoryRssBytes! / (1024 * 1024)).round();

  bool get cpuPressureHigh =>
      slowFrame33Rate >= 0.10 ||
      slowFrames100ms > 0 ||
      worstFrameMs >= 100 ||
      messageBuildsDelta >= 500;

  bool get memoryPressureHigh =>
      memoryRssBytes != null && memoryRssBytes! >= 1024 * 1024 * 1024;

  String get cpuPressureLabel => cpuPressureHigh ? 'high' : 'normal';

  String get activeTimersLabel =>
      activeTimers.isEmpty ? 'none' : activeTimers.join(', ');

  Map<String, Object> toLogFields() => {
        'reason': reason,
        'platform': platform,
        'elapsedSec': elapsedSeconds.toStringAsFixed(1),
        'frames': frames,
        'fps': fps.toStringAsFixed(1),
        'slowFrames16ms': slowFrames16ms,
        'slowFrames33ms': slowFrames33ms,
        'slowFrames100ms': slowFrames100ms,
        'slowFrame16Rate': slowFrame16Rate.toStringAsFixed(3),
        'slowFrame33Rate': slowFrame33Rate.toStringAsFixed(3),
        'worstFrameMs': worstFrameMs,
        'worstBuildMs': worstBuildMs,
        'worstRasterMs': worstRasterMs,
        'homeBuildsDelta': homeBuildsDelta,
        'conversationBuildsDelta': conversationBuildsDelta,
        'messageBuildsDelta': messageBuildsDelta,
        'summaryRevisionsDelta': summaryRevisionsDelta,
        'activeTurnRevisionsDelta': activeTurnRevisionsDelta,
        'streamFlushesDelta': streamFlushesDelta,
        'chatEventsDelta': chatEventsDelta,
        'activeTimers': activeTimers.isEmpty ? 'none' : activeTimers.join(','),
        'workforceSubscriptions': workforceSubscriptions,
        'workforceReconnectTimers': workforceReconnectTimers,
        'hydratingChats': hydratingChats,
        'pendingAssistantBuffers': pendingAssistantBuffers,
        'chats': chats,
        'memoryRssBytes': memoryRssBytes ?? 'n/a',
        'memoryRssMiB': memoryRssBytes == null ? 'n/a' : memoryRssMiB,
        'cpuPressureHigh': cpuPressureHigh,
        'memoryPressureHigh': memoryPressureHigh,
        'snapshot': snapshot.toLogFields(),
      };

  @override
  String toString() => toLogFields().toString();
}

const int _chatPerformanceVisibleMessageEstimateLimit = 40;

int _estimateVisibleMessagePressure(ChatConversation chat) {
  if (chat.messages.isEmpty) {
    return 0;
  }
  return chat.messages.length < _chatPerformanceVisibleMessageEstimateLimit
      ? chat.messages.length
      : _chatPerformanceVisibleMessageEstimateLimit;
}

int _estimateMarkdownBlockPressure(ChatConversation chat) {
  var blocks = 0;
  // Keep markdown pressure estimation bounded. The active/latest assistant turn
  // dominates streaming cost, and older off-screen messages should not be
  // rescanned for every provider delta.
  final start = chat.messages.length > 40 ? chat.messages.length - 40 : 0;
  for (var i = start; i < chat.messages.length; i += 1) {
    final message = chat.messages[i];
    if (message.role != MessageRole.assistant) {
      continue;
    }
    blocks += _estimateMarkdownBlocksForText(message.text);
    for (final element in message.displayElements) {
      if (element.kind == ConversationElementKind.text ||
          element.kind == ConversationElementKind.reasoning) {
        blocks += _estimateMarkdownBlocksForText(element.text);
      } else if (element.kind == ConversationElementKind.tool) {
        blocks += 1;
      }
    }
  }
  return blocks;
}

int _estimateMarkdownBlocksForText(String text) {
  final trimmed = text.trim();
  if (trimmed.isEmpty) {
    return 0;
  }
  var blocks = 1;
  final lines = trimmed.split('\n');
  var inFence = false;
  for (final rawLine in lines) {
    final line = rawLine.trimLeft();
    if (line.startsWith('```') || line.startsWith('~~~')) {
      blocks += 1;
      inFence = !inFence;
      continue;
    }
    if (inFence) {
      continue;
    }
    if (line.startsWith('#') ||
        line.startsWith('- ') ||
        line.startsWith('* ') ||
        line.startsWith('>') ||
        line.startsWith('|') ||
        RegExp(r'^\d+[.)]\s').hasMatch(line)) {
      blocks += 1;
    }
  }
  return blocks;
}

enum ChatPerformancePressure {
  normal,
  longConversation,
  streamingHighPressure,
  multiChatPressure,
}

@immutable
class ChatPerformanceDecision {
  const ChatPerformanceDecision({
    required this.pressure,
    required this.deferLatestAssistantRichContent,
    required this.relaxStreamFlushCadence,
    required this.evictInactiveDetails,
    required this.streamFlushDelay,
  });

  final ChatPerformancePressure pressure;
  final bool deferLatestAssistantRichContent;
  final bool relaxStreamFlushCadence;
  final bool evictInactiveDetails;
  final Duration streamFlushDelay;

  bool get highPressure => pressure != ChatPerformancePressure.normal;

  Map<String, Object> toLogFields() => {
        'pressure': pressure.name,
        'deferLatestAssistantRichContent': deferLatestAssistantRichContent,
        'relaxStreamFlushCadence': relaxStreamFlushCadence,
        'evictInactiveDetails': evictInactiveDetails,
        'streamFlushDelayMs': streamFlushDelay.inMilliseconds,
      };
}

class ChatPerformancePolicy {
  const ChatPerformancePolicy({
    this.longConversationMessageThreshold = 40,
    this.longConversationAssistantThreshold = 20,
    this.longConversationVisibleMessageThreshold = 32,
    this.longConversationTextThreshold = 180000,
    this.streamingAssistantTextThreshold = 16000,
    this.streamingPendingTextThreshold = 1024,
    this.markdownBlockThreshold = 32,
    this.hydratedConversationThreshold = 4,
    this.normalStreamFlushDelay = const Duration(milliseconds: 16),
    this.relaxedStreamFlushDelay = const Duration(milliseconds: 96),
  });

  final int longConversationMessageThreshold;
  final int longConversationAssistantThreshold;
  final int longConversationVisibleMessageThreshold;
  final int longConversationTextThreshold;
  final int streamingAssistantTextThreshold;
  final int streamingPendingTextThreshold;
  final int markdownBlockThreshold;
  final int hydratedConversationThreshold;
  final Duration normalStreamFlushDelay;
  final Duration relaxedStreamFlushDelay;

  bool shouldFollowStreamingOutput({
    required double pixels,
    required double maxScrollExtent,
    required double viewportDimension,
  }) {
    final distanceFromBottom = maxScrollExtent - pixels;
    final threshold = viewportDimension * 0.35;
    return distanceFromBottom <= threshold;
  }

  ChatPerformanceDecision evaluate(ChatPerformanceSnapshot snapshot) {
    final longConversation = snapshot.messageCount >=
            longConversationMessageThreshold ||
        snapshot.assistantMessageCount >= longConversationAssistantThreshold ||
        snapshot.visibleMessageCountEstimate >=
            longConversationVisibleMessageThreshold ||
        snapshot.totalRetainedTextChars >= longConversationTextThreshold;
    final multiChatPressure =
        snapshot.hydratedConversationCount > hydratedConversationThreshold;
    final richStreamingPressure = snapshot.busy &&
        (longConversation ||
            snapshot.activeAssistantTextChars >=
                streamingAssistantTextThreshold ||
            snapshot.pendingStreamTextChars >= streamingPendingTextThreshold ||
            snapshot.markdownBlockCountEstimate >= markdownBlockThreshold);

    if (richStreamingPressure) {
      return ChatPerformanceDecision(
        pressure: ChatPerformancePressure.streamingHighPressure,
        deferLatestAssistantRichContent: true,
        relaxStreamFlushCadence: true,
        evictInactiveDetails: multiChatPressure,
        streamFlushDelay: relaxedStreamFlushDelay,
      );
    }

    if (multiChatPressure) {
      return ChatPerformanceDecision(
        pressure: ChatPerformancePressure.multiChatPressure,
        deferLatestAssistantRichContent: false,
        relaxStreamFlushCadence: false,
        evictInactiveDetails: true,
        streamFlushDelay: normalStreamFlushDelay,
      );
    }

    if (longConversation) {
      return ChatPerformanceDecision(
        pressure: ChatPerformancePressure.longConversation,
        deferLatestAssistantRichContent: false,
        relaxStreamFlushCadence: false,
        evictInactiveDetails: false,
        streamFlushDelay: normalStreamFlushDelay,
      );
    }

    return ChatPerformanceDecision(
      pressure: ChatPerformancePressure.normal,
      deferLatestAssistantRichContent: false,
      relaxStreamFlushCadence: false,
      evictInactiveDetails: false,
      streamFlushDelay: normalStreamFlushDelay,
    );
  }
}

enum ChatPerformanceEventKind {
  text,
  reasoning,
  tool,
  ask,
  done,
  error,
  stopped,
  compaction,
  heartbeat,
  other,
}

ChatPerformanceEventKind chatPerformanceEventKindForRuntimeType(String type) {
  switch (type) {
    case 'text':
      return ChatPerformanceEventKind.text;
    case 'reasoning':
      return ChatPerformanceEventKind.reasoning;
    case 'tool':
      return ChatPerformanceEventKind.tool;
    case 'ask':
      return ChatPerformanceEventKind.ask;
    case 'done':
      return ChatPerformanceEventKind.done;
    case 'error':
      return ChatPerformanceEventKind.error;
    case 'stopped':
      return ChatPerformanceEventKind.stopped;
    case 'compaction':
      return ChatPerformanceEventKind.compaction;
    case 'heartbeat':
    case 'token_speed':
    case 'tokenSpeed':
    case 'context':
      return ChatPerformanceEventKind.heartbeat;
    default:
      return ChatPerformanceEventKind.other;
  }
}

enum ChatPerformanceScrollAction {
  none,
  followNow,
  coalesce,
}

enum ChatPerformanceConversationUpdateScope {
  full,
  activeTurn,
}

@immutable
class ChatPerformanceGovernorDecision {
  const ChatPerformanceGovernorDecision({
    required this.policy,
    required this.streamFlushDelay,
    required this.flushPendingTextNow,
    required this.notifyActiveConversation,
    required this.conversationUpdateScope,
    required this.notifyActiveTurn,
    required this.notifySummaries,
    required this.scrollAction,
    required this.evictInactiveDetails,
  });

  final ChatPerformanceDecision policy;
  final Duration streamFlushDelay;
  final bool flushPendingTextNow;
  final bool notifyActiveConversation;
  final ChatPerformanceConversationUpdateScope conversationUpdateScope;
  final bool notifyActiveTurn;
  final bool notifySummaries;
  final ChatPerformanceScrollAction scrollAction;
  final bool evictInactiveDetails;

  Map<String, Object> toLogFields() => {
        ...policy.toLogFields(),
        'streamFlushDelayMs': streamFlushDelay.inMilliseconds,
        'flushPendingTextNow': flushPendingTextNow,
        'notifyActiveConversation': notifyActiveConversation,
        'conversationUpdateScope': conversationUpdateScope.name,
        'notifyActiveTurn': notifyActiveTurn,
        'notifySummaries': notifySummaries,
        'scrollAction': scrollAction.name,
        'evictInactiveDetails': evictInactiveDetails,
      };
}

class ChatPerformanceGovernor {
  const ChatPerformanceGovernor({
    this.policy = const ChatPerformancePolicy(),
    this.maxStreamFlushDelay = const Duration(milliseconds: 260),
  });

  final ChatPerformancePolicy policy;
  final Duration maxStreamFlushDelay;

  ChatPerformanceGovernorDecision evaluate(
    ChatPerformanceSnapshot snapshot, {
    required ChatPerformanceEventKind eventKind,
    required bool chatActive,
    required bool userNearBottom,
  }) {
    final safeSnapshot = _snapshotIsValid(snapshot)
        ? snapshot
        : ChatPerformanceSnapshot.empty(activeChatId: snapshot.activeChatId);
    final policyDecision = policy.evaluate(safeSnapshot);
    final terminal = _eventFlushesImmediately(eventKind);
    final progress = _eventIsProgress(eventKind);
    // For active streaming progress events, always use activeTurn scope to avoid
    // rebuilding the entire conversation list. This is the primary fix for lag
    // in long-term conversations with high turn loops. Previously, the scope was
    // only activeTurn under high pressure, causing full conversation rebuilds on
    // every 16ms stream event for all conversations.
    final streamingProgressEvent = chatActive &&
        progress &&
        !terminal &&
        _eventCanUseActiveTurnScope(eventKind);

    final useActiveTurnScope =
        streamingProgressEvent && policyDecision.relaxStreamFlushCadence;

    // High pressure still applies to stream cadence and content deferral.
    final highPressureProgress =
        chatActive && progress && policyDecision.relaxStreamFlushCadence;
    final conversationUpdateScope = useActiveTurnScope
        ? ChatPerformanceConversationUpdateScope.activeTurn
        : ChatPerformanceConversationUpdateScope.full;
    final notifyActive = chatActive &&
        conversationUpdateScope == ChatPerformanceConversationUpdateScope.full;
    final notifyActiveTurn = chatActive &&
        conversationUpdateScope ==
            ChatPerformanceConversationUpdateScope.activeTurn;
    final notifySummaries = !chatActive ||
        terminal ||
        eventKind == ChatPerformanceEventKind.ask ||
        (progress &&
            eventKind != ChatPerformanceEventKind.text &&
            !highPressureProgress);
    final delay = terminal
        ? Duration.zero
        : _boundedDelay(policyDecision.streamFlushDelay);
    final scrollAction = !chatActive || !userNearBottom
        ? ChatPerformanceScrollAction.none
        : terminal
            ? ChatPerformanceScrollAction.followNow
            : policyDecision.relaxStreamFlushCadence
                ? ChatPerformanceScrollAction.coalesce
                : ChatPerformanceScrollAction.followNow;

    return ChatPerformanceGovernorDecision(
      policy: policyDecision,
      streamFlushDelay: delay,
      flushPendingTextNow: terminal,
      notifyActiveConversation: notifyActive,
      conversationUpdateScope: conversationUpdateScope,
      notifyActiveTurn: notifyActiveTurn,
      notifySummaries: notifySummaries,
      scrollAction: scrollAction,
      evictInactiveDetails: policyDecision.evictInactiveDetails,
    );
  }

  Duration _boundedDelay(Duration delay) {
    if (delay > maxStreamFlushDelay) {
      return maxStreamFlushDelay;
    }
    if (delay.isNegative) {
      return policy.normalStreamFlushDelay;
    }
    return delay;
  }

  bool _eventFlushesImmediately(ChatPerformanceEventKind eventKind) {
    switch (eventKind) {
      case ChatPerformanceEventKind.ask:
      case ChatPerformanceEventKind.done:
      case ChatPerformanceEventKind.error:
      case ChatPerformanceEventKind.stopped:
        return true;
      case ChatPerformanceEventKind.text:
      case ChatPerformanceEventKind.reasoning:
      case ChatPerformanceEventKind.tool:
      case ChatPerformanceEventKind.compaction:
      case ChatPerformanceEventKind.heartbeat:
      case ChatPerformanceEventKind.other:
        return false;
    }
  }

  bool _eventIsProgress(ChatPerformanceEventKind eventKind) {
    switch (eventKind) {
      case ChatPerformanceEventKind.tool:
      case ChatPerformanceEventKind.reasoning:
      case ChatPerformanceEventKind.text:
      case ChatPerformanceEventKind.compaction:
      case ChatPerformanceEventKind.heartbeat:
      case ChatPerformanceEventKind.other:
        return true;
      case ChatPerformanceEventKind.ask:
      case ChatPerformanceEventKind.done:
      case ChatPerformanceEventKind.error:
      case ChatPerformanceEventKind.stopped:
        return false;
    }
  }

  bool _eventCanUseActiveTurnScope(ChatPerformanceEventKind eventKind) {
    switch (eventKind) {
      case ChatPerformanceEventKind.tool:
      case ChatPerformanceEventKind.reasoning:
      case ChatPerformanceEventKind.text:
      case ChatPerformanceEventKind.compaction:
      case ChatPerformanceEventKind.heartbeat:
      case ChatPerformanceEventKind.other:
        return true;
      case ChatPerformanceEventKind.ask:
      case ChatPerformanceEventKind.done:
      case ChatPerformanceEventKind.error:
      case ChatPerformanceEventKind.stopped:
        return false;
    }
  }

  bool _snapshotIsValid(ChatPerformanceSnapshot snapshot) {
    return snapshot.messageCount >= 0 &&
        snapshot.userMessageCount >= 0 &&
        snapshot.assistantMessageCount >= 0 &&
        snapshot.totalRetainedTextChars >= 0 &&
        snapshot.activeAssistantTextChars >= 0 &&
        snapshot.queuedInputCount >= 0 &&
        snapshot.pendingStreamTextChars >= 0 &&
        snapshot.hydratedConversationCount >= 0 &&
        snapshot.cachedSummaryCount >= 0 &&
        snapshot.visibleMessageCountEstimate >= 0 &&
        snapshot.markdownBlockCountEstimate >= 0;
  }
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
    this.activeChatEvents = 0,
    this.inactiveChatEvents = 0,
    this.activeStreamTextFlushes = 0,
    this.inactiveStreamTextFlushes = 0,
    this.summaryRevisions = 0,
    this.sidebarBuilds = 0,
    this.rightPanelBuilds = 0,
    this.markdownPressureSamples = 0,
    this.historyHydrations = 0,
    this.throttledScrollToBottomRequests = 0,
    this.policyDecisions = 0,
    this.cheapStreamingRenderActivations = 0,
    this.detailEvictions = 0,
    this.inactiveStreamTextCharsReceived = 0,
    this.inactiveStreamTextCharsRetained = 0,
    this.hydrationBufferedEvents = 0,
    this.hydrationReplayedEvents = 0,
    this.hydrationSkippedEvents = 0,
  });

  final int homeBuilds;
  final int conversationSurfaceBuilds;
  final int messageBuilds;
  final int activeConversationRevisions;
  final int streamTextFlushes;
  final int scrollToBottomRequests;
  final int skippedScrollToBottomRequests;
  final int activeChatEvents;
  final int inactiveChatEvents;
  final int activeStreamTextFlushes;
  final int inactiveStreamTextFlushes;
  final int summaryRevisions;
  final int sidebarBuilds;
  final int rightPanelBuilds;
  final int markdownPressureSamples;
  final int historyHydrations;
  final int throttledScrollToBottomRequests;
  final int policyDecisions;
  final int cheapStreamingRenderActivations;
  final int detailEvictions;
  final int inactiveStreamTextCharsReceived;
  final int inactiveStreamTextCharsRetained;
  final int hydrationBufferedEvents;
  final int hydrationReplayedEvents;
  final int hydrationSkippedEvents;

  ChatPerformanceCounters copyWith({
    int? homeBuilds,
    int? conversationSurfaceBuilds,
    int? messageBuilds,
    int? activeConversationRevisions,
    int? streamTextFlushes,
    int? scrollToBottomRequests,
    int? skippedScrollToBottomRequests,
    int? activeChatEvents,
    int? inactiveChatEvents,
    int? activeStreamTextFlushes,
    int? inactiveStreamTextFlushes,
    int? summaryRevisions,
    int? sidebarBuilds,
    int? rightPanelBuilds,
    int? markdownPressureSamples,
    int? historyHydrations,
    int? throttledScrollToBottomRequests,
    int? policyDecisions,
    int? cheapStreamingRenderActivations,
    int? detailEvictions,
    int? inactiveStreamTextCharsReceived,
    int? inactiveStreamTextCharsRetained,
    int? hydrationBufferedEvents,
    int? hydrationReplayedEvents,
    int? hydrationSkippedEvents,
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
      activeChatEvents: activeChatEvents ?? this.activeChatEvents,
      inactiveChatEvents: inactiveChatEvents ?? this.inactiveChatEvents,
      activeStreamTextFlushes:
          activeStreamTextFlushes ?? this.activeStreamTextFlushes,
      inactiveStreamTextFlushes:
          inactiveStreamTextFlushes ?? this.inactiveStreamTextFlushes,
      summaryRevisions: summaryRevisions ?? this.summaryRevisions,
      sidebarBuilds: sidebarBuilds ?? this.sidebarBuilds,
      rightPanelBuilds: rightPanelBuilds ?? this.rightPanelBuilds,
      markdownPressureSamples:
          markdownPressureSamples ?? this.markdownPressureSamples,
      historyHydrations: historyHydrations ?? this.historyHydrations,
      throttledScrollToBottomRequests: throttledScrollToBottomRequests ??
          this.throttledScrollToBottomRequests,
      policyDecisions: policyDecisions ?? this.policyDecisions,
      cheapStreamingRenderActivations: cheapStreamingRenderActivations ??
          this.cheapStreamingRenderActivations,
      detailEvictions: detailEvictions ?? this.detailEvictions,
      inactiveStreamTextCharsReceived: inactiveStreamTextCharsReceived ??
          this.inactiveStreamTextCharsReceived,
      inactiveStreamTextCharsRetained: inactiveStreamTextCharsRetained ??
          this.inactiveStreamTextCharsRetained,
      hydrationBufferedEvents:
          hydrationBufferedEvents ?? this.hydrationBufferedEvents,
      hydrationReplayedEvents:
          hydrationReplayedEvents ?? this.hydrationReplayedEvents,
      hydrationSkippedEvents:
          hydrationSkippedEvents ?? this.hydrationSkippedEvents,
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
      'activeChatEvents': activeChatEvents,
      'inactiveChatEvents': inactiveChatEvents,
      'activeStreamTextFlushes': activeStreamTextFlushes,
      'inactiveStreamTextFlushes': inactiveStreamTextFlushes,
      'summaryRevisions': summaryRevisions,
      'sidebarBuilds': sidebarBuilds,
      'rightPanelBuilds': rightPanelBuilds,
      'markdownPressureSamples': markdownPressureSamples,
      'historyHydrations': historyHydrations,
      'throttledScrollToBottomRequests': throttledScrollToBottomRequests,
      'policyDecisions': policyDecisions,
      'cheapStreamingRenderActivations': cheapStreamingRenderActivations,
      'detailEvictions': detailEvictions,
      'inactiveStreamTextCharsReceived': inactiveStreamTextCharsReceived,
      'inactiveStreamTextCharsRetained': inactiveStreamTextCharsRetained,
      'hydrationBufferedEvents': hydrationBufferedEvents,
      'hydrationReplayedEvents': hydrationReplayedEvents,
      'hydrationSkippedEvents': hydrationSkippedEvents,
    };
  }
}

/// Coalesces high-frequency chat UI work onto a single timer.
///
/// Streaming providers can emit many small deltas faster than Flutter can
/// paint. This helper keeps only one pending flush timer, lets later events
/// relax the delay when needed, and still supports immediate terminal flushes.
class ChatStreamUiBatcher {
  ChatStreamUiBatcher({
    Timer Function(Duration delay, void Function() callback)? createTimer,
  }) : _createTimer = createTimer ?? Timer.new;

  final Timer Function(Duration delay, void Function() callback) _createTimer;
  Timer? _timer;
  DateTime? _scheduledAt;
  Duration? _scheduledDelay;

  bool get isScheduled => _timer != null;

  Duration? get scheduledDelay => _scheduledDelay;

  /// Schedules [flush] unless an equal or earlier flush is already pending.
  ///
  /// A zero or negative [delay] flushes immediately. If [delay] is shorter than
  /// the remaining pending delay, the existing timer is replaced so urgent UI
  /// work does not wait behind a relaxed cadence.
  void schedule(Duration delay, void Function() flush) {
    if (delay <= Duration.zero) {
      flushNow(flush);
      return;
    }

    final now = DateTime.now();
    final timer = _timer;
    if (timer != null) {
      final scheduledAt = _scheduledAt;
      final scheduledDelay = _scheduledDelay;
      if (scheduledAt != null && scheduledDelay != null) {
        final elapsed = now.difference(scheduledAt);
        final remaining = scheduledDelay - elapsed;
        if (remaining <= delay) {
          return;
        }
      } else {
        return;
      }
      timer.cancel();
    }

    _scheduledAt = now;
    _scheduledDelay = delay;
    _timer = _createTimer(delay, () {
      _timer = null;
      _scheduledAt = null;
      _scheduledDelay = null;
      flush();
    });
  }

  void flushNow(void Function() flush) {
    cancel();
    flush();
  }

  void cancel() {
    _timer?.cancel();
    _timer = null;
    _scheduledAt = null;
    _scheduledDelay = null;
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

  void recordStreamTextFlush(
    ChatPerformanceSnapshot snapshot, {
    bool active = true,
    String? chatId,
  }) {
    if (!enabled) {
      return;
    }
    lastSnapshot = snapshot;
    counters = counters.copyWith(
      streamTextFlushes: counters.streamTextFlushes + 1,
      activeStreamTextFlushes: active
          ? counters.activeStreamTextFlushes + 1
          : counters.activeStreamTextFlushes,
      inactiveStreamTextFlushes: active
          ? counters.inactiveStreamTextFlushes
          : counters.inactiveStreamTextFlushes + 1,
    );
    _logCounterIfDue(
      'streamTextFlush active=$active chatId=${chatId ?? snapshot.activeChatId} '
      'snapshot=${snapshot.toLogFields()}',
      counters.streamTextFlushes,
    );
  }

  void recordScrollToBottom({
    required bool immediate,
    required bool scheduledAlready,
    bool throttled = false,
  }) {
    if (!enabled) {
      return;
    }
    counters = counters.copyWith(
      scrollToBottomRequests: counters.scrollToBottomRequests + 1,
      skippedScrollToBottomRequests: scheduledAlready
          ? counters.skippedScrollToBottomRequests + 1
          : counters.skippedScrollToBottomRequests,
      throttledScrollToBottomRequests: throttled
          ? counters.throttledScrollToBottomRequests + 1
          : counters.throttledScrollToBottomRequests,
    );
    _logCounterIfDue(
      'scrollToBottom immediate=$immediate scheduledAlready=$scheduledAlready '
      'throttled=$throttled',
      counters.scrollToBottomRequests,
    );
  }

  void recordChatEvent({
    required String chatId,
    required bool active,
    required String eventType,
  }) {
    if (!enabled) {
      return;
    }
    counters = counters.copyWith(
      activeChatEvents:
          active ? counters.activeChatEvents + 1 : counters.activeChatEvents,
      inactiveChatEvents: active
          ? counters.inactiveChatEvents
          : counters.inactiveChatEvents + 1,
    );
    _logCounterIfDue(
      'chatEvent active=$active type=$eventType chatId=$chatId',
      active ? counters.activeChatEvents : counters.inactiveChatEvents,
    );
  }

  void recordSummaryRevision({required String reason}) {
    if (!enabled) {
      return;
    }
    counters = counters.copyWith(
      summaryRevisions: counters.summaryRevisions + 1,
    );
    _logCounterIfDue(
      'summaryRevision reason=$reason',
      counters.summaryRevisions,
    );
  }

  void recordSidebarBuild({
    required int projectCount,
    required int historyCount,
  }) {
    if (!enabled) {
      return;
    }
    counters = counters.copyWith(sidebarBuilds: counters.sidebarBuilds + 1);
    _logCounterIfDue(
      'sidebarBuild projects=$projectCount history=$historyCount',
      counters.sidebarBuilds,
    );
  }

  void recordRightPanelBuild({
    required int tabCount,
    required String selectedMode,
  }) {
    if (!enabled) {
      return;
    }
    counters =
        counters.copyWith(rightPanelBuilds: counters.rightPanelBuilds + 1);
    _logCounterIfDue(
      'rightPanelBuild tabs=$tabCount selectedMode=$selectedMode',
      counters.rightPanelBuilds,
    );
  }

  void recordMarkdownPressure({
    required String chatId,
    required int textLength,
    required int blockCount,
    required bool cacheHit,
  }) {
    if (!enabled) {
      return;
    }
    counters = counters.copyWith(
      markdownPressureSamples: counters.markdownPressureSamples + 1,
    );
    _logCounterIfDue(
      'markdownPressure chatId=$chatId textLength=$textLength '
      'blockCount=$blockCount cacheHit=$cacheHit',
      counters.markdownPressureSamples,
    );
  }

  void recordHistoryHydration({
    required String chatId,
    required int messageCount,
    required int retainedTextChars,
    required Duration duration,
  }) {
    if (!enabled) {
      return;
    }
    counters =
        counters.copyWith(historyHydrations: counters.historyHydrations + 1);
    _logCounterIfDue(
      'historyHydration chatId=$chatId messages=$messageCount '
      'retainedTextChars=$retainedTextChars durationMs=${duration.inMilliseconds}',
      counters.historyHydrations,
    );
  }

  void recordPolicyDecision(
    ChatPerformanceDecision decision, {
    ChatPerformanceSnapshot? snapshot,
    bool? cheapStreamingRenderActive,
  }) {
    if (!enabled) {
      return;
    }
    if (snapshot != null) {
      lastSnapshot = snapshot;
    }
    final cheapActive =
        cheapStreamingRenderActive ?? decision.deferLatestAssistantRichContent;
    counters = counters.copyWith(
      policyDecisions: counters.policyDecisions + 1,
      cheapStreamingRenderActivations: cheapActive
          ? counters.cheapStreamingRenderActivations + 1
          : counters.cheapStreamingRenderActivations,
    );
    final snapshotLog =
        snapshot == null ? '' : ' snapshot=${snapshot.toLogFields()}';
    _logCounterIfDue(
      'policyDecision pressure=${decision.pressure.name} '
      'cheapStreamingRenderActive=$cheapActive '
      'decision=${decision.toLogFields()}$snapshotLog',
      counters.policyDecisions,
    );
  }

  void recordDetailEvictions(int totalEvictions) {
    if (!enabled) {
      return;
    }
    final delta = totalEvictions - counters.detailEvictions;
    counters = counters.copyWith(detailEvictions: totalEvictions);
    if (delta != 0 || totalEvictions == 0) {
      _logCounterIfDue(
        'detailEvictions total=$totalEvictions delta=$delta',
        totalEvictions,
      );
    }
  }

  void recordDetailEviction({
    required int evictedCount,
    required int retainedCount,
  }) {
    if (!enabled) {
      return;
    }
    counters = counters.copyWith(
      detailEvictions: counters.detailEvictions + evictedCount,
    );
    _logCounterIfDue(
      'detailEviction evicted=$evictedCount retained=$retainedCount',
      counters.detailEvictions,
    );
  }

  void recordInactiveStreamTextRetention({
    required int receivedChars,
    required int retainedChars,
  }) {
    if (!enabled) {
      return;
    }
    final safeReceived = receivedChars < 0 ? 0 : receivedChars;
    final safeRetained = retainedChars < 0 ? 0 : retainedChars;
    counters = counters.copyWith(
      inactiveStreamTextCharsReceived:
          counters.inactiveStreamTextCharsReceived + safeReceived,
      inactiveStreamTextCharsRetained:
          counters.inactiveStreamTextCharsRetained + safeRetained,
    );
    _logCounterIfDue(
      'inactiveStreamTextRetention received=$safeReceived retained=$safeRetained',
      counters.inactiveStreamTextCharsReceived,
    );
  }

  void recordHydrationBufferedEvent({
    required String chatId,
    required String eventType,
    required int seq,
    required int bufferedCount,
  }) {
    if (!enabled) {
      return;
    }
    counters = counters.copyWith(
      hydrationBufferedEvents: counters.hydrationBufferedEvents + 1,
    );
    _logCounterIfDue(
      'hydrationBufferedEvent chatId=$chatId type=$eventType '
      'seq=$seq buffered=$bufferedCount',
      counters.hydrationBufferedEvents,
    );
  }

  void recordHydrationReplay({
    required String chatId,
    required int loadedThroughSeq,
    required int bufferedCount,
    required int replayedCount,
    required int skippedCount,
  }) {
    if (!enabled) {
      return;
    }
    counters = counters.copyWith(
      hydrationReplayedEvents: counters.hydrationReplayedEvents + replayedCount,
      hydrationSkippedEvents: counters.hydrationSkippedEvents + skippedCount,
    );
    _logCounterIfDue(
      'hydrationReplay chatId=$chatId loadedThroughSeq=$loadedThroughSeq '
      'buffered=$bufferedCount replayed=$replayedCount skipped=$skippedCount',
      counters.hydrationReplayedEvents + counters.hydrationSkippedEvents,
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
