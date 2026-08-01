// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Extracted from taste_code_home.dart to keep home state focused on state flow.
part of '../tastecode_ui.dart';

const int _kInitialConversationRenderMessageWindow = 40;
const int _kConversationRenderMessageWindowIncrement = 40;
const int _kConversationRenderWindowThreshold = 80;

class _TasteCodeNewChatLanding extends StatelessWidget {
  const _TasteCodeNewChatLanding({
    required this.projectName,
    required this.composer,
    required this.onInsertPrompt,
  });

  final String projectName;
  final Widget composer;
  final ValueChanged<String> onInsertPrompt;

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;
    return DecoratedBox(
      decoration: BoxDecoration(
        gradient: LinearGradient(
          begin: Alignment.topCenter,
          end: Alignment.bottomCenter,
          colors: palette.darkPanels
              ? [palette.appBackground, palette.conversationBackground]
              : const [Color(0xffffffff), Color(0xffffffff)],
        ),
      ),
      child: LayoutBuilder(
        builder: (context, constraints) {
          final mobileLayout = isMobileLayout(context);
          final minHeight =
              constraints.maxHeight > 56 ? constraints.maxHeight - 56 : 0.0;
          return SingleChildScrollView(
            padding: EdgeInsets.fromLTRB(
              mobileLayout ? 14 : 24,
              mobileLayout ? 18 : 28,
              mobileLayout ? 14 : 24,
              math.max(MediaQuery.paddingOf(context).bottom,
                      mobileLayout ? 14 : 28) +
                  8,
            ),
            child: ConstrainedBox(
              constraints: BoxConstraints(minHeight: minHeight),
              child: Center(
                child: ConstrainedBox(
                  constraints: const BoxConstraints(maxWidth: 850),
                  child: Column(
                    mainAxisSize: MainAxisSize.min,
                    children: [
                      _NewChatWelcomeBanner(projectName: projectName),
                      const SizedBox(height: 18),
                      composer,
                      const SizedBox(height: 18),
                      _NewChatGuide(onInsertPrompt: onInsertPrompt),
                    ],
                  ),
                ),
              ),
            ),
          );
        },
      ),
    );
  }
}

class _OnboardingStatusCard extends StatelessWidget {
  const _OnboardingStatusCard({
    required this.status,
    required this.loading,
    required this.error,
    required this.onRefresh,
    required this.onOpenProviderSetup,
  });

  final RuntimeOnboardingStatus? status;
  final bool loading;
  final String error;
  final Future<void> Function() onRefresh;
  final VoidCallback onOpenProviderSetup;

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;
    final current = status;
    final ready = current?.ready == true;
    final title = ready
        ? 'TasteCode is ready'
        : current == null && loading
            ? 'Checking setup…'
            : 'Finish setup';
    final message = current?.recommendedStep.message.trim().isNotEmpty == true
        ? current!.recommendedStep.message
        : error.trim().isNotEmpty
            ? error.trim()
            : ready
                ? 'Ready to use.'
                : 'Complete the next setup step to start.';
    return Container(
      width: double.infinity,
      padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 10),
      decoration: BoxDecoration(
        color: palette.elevatedPanel,
        borderRadius: BorderRadius.circular(12),
        border: Border.all(
            color: ready
                ? palette.green.withValues(alpha: 0.28)
                : palette.line.withValues(alpha: 0.72)),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              Icon(ready ? Icons.verified_rounded : Icons.task_alt_rounded,
                  size: 18, color: ready ? palette.green : palette.blue),
              const SizedBox(width: 8),
              Expanded(
                child: Text(
                  title,
                  style: Theme.of(context).textTheme.titleMedium?.copyWith(
                        fontWeight: FontWeight.w800,
                        color: palette.text,
                      ),
                ),
              ),
              if (loading)
                const SizedBox(
                  width: 18,
                  height: 18,
                  child: CircularProgressIndicator(strokeWidth: 2),
                )
              else
                TextButton.icon(
                  onPressed: () => unawaited(onRefresh()),
                  icon: const Icon(Icons.refresh_rounded, size: 16),
                  label: const Text('Refresh'),
                ),
            ],
          ),
          const SizedBox(height: 6),
          Text(
            message,
            maxLines: 2,
            overflow: TextOverflow.ellipsis,
            style: Theme.of(context).textTheme.bodySmall?.copyWith(
                  color: palette.muted,
                  height: 1.25,
                ),
          ),
          if (!ready) ...[
            const SizedBox(height: 8),
            Wrap(
              spacing: 6,
              runSpacing: 6,
              children: [
                _OnboardingPill(
                    label: 'Provider',
                    ready: current?.provider.ready == true,
                    detail: current?.provider.status ?? 'checking'),
                _OnboardingPill(
                    label: 'Workspace',
                    ready: current?.workspace.ready == true,
                    detail: current?.workspace.status ?? 'checking'),
              ],
            ),
          ],
          if (current?.diagnostics.isNotEmpty == true) ...[
            const SizedBox(height: 12),
            for (final diagnostic in current!.diagnostics.take(2))
              Padding(
                padding: const EdgeInsets.only(top: 6),
                child: Row(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Icon(Icons.info_outline_rounded,
                        size: 16, color: palette.muted),
                    const SizedBox(width: 8),
                    Expanded(
                      child: Text(
                        diagnostic.action.trim().isEmpty
                            ? diagnostic.summary
                            : '${diagnostic.summary} ${diagnostic.action}',
                        style: Theme.of(context).textTheme.bodySmall?.copyWith(
                              color: palette.muted,
                            ),
                      ),
                    ),
                  ],
                ),
              ),
          ],
          if (current?.provider.ready != true) ...[
            const SizedBox(height: 10),
            FilledButton.icon(
              style: FilledButton.styleFrom(
                minimumSize: const Size(0, 30),
                padding: const EdgeInsets.symmetric(horizontal: 10),
                textStyle: const TextStyle(fontSize: 12),
                tapTargetSize: MaterialTapTargetSize.shrinkWrap,
              ),
              onPressed: onOpenProviderSetup,
              icon: const Icon(Icons.tune_rounded, size: 15),
              label: const Text('Configure'),
            ),
          ],
        ],
      ),
    );
  }
}

class _OnboardingPill extends StatelessWidget {
  const _OnboardingPill({
    required this.label,
    required this.ready,
    required this.detail,
  });

  final String label;
  final bool ready;
  final String detail;

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;
    final color = ready ? palette.green : palette.muted;
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 4),
      decoration: BoxDecoration(
        color: color.withValues(alpha: 0.08),
        borderRadius: BorderRadius.circular(999),
        border: Border.all(color: color.withValues(alpha: 0.24)),
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          Icon(
              ready
                  ? Icons.check_circle_rounded
                  : Icons.radio_button_unchecked_rounded,
              size: 14,
              color: color),
          const SizedBox(width: 6),
          Text(
            '$label · $detail',
            style: Theme.of(context).textTheme.labelSmall?.copyWith(
                  color: palette.text,
                  fontWeight: FontWeight.w700,
                ),
          ),
        ],
      ),
    );
  }
}

@visibleForTesting
class ActiveTurnRevisionBuilder extends StatelessWidget {
  const ActiveTurnRevisionBuilder({
    super.key,
    required this.revision,
    required this.childBuilder,
  });

  final ValueListenable<int> revision;
  final WidgetBuilder childBuilder;

  @override
  Widget build(BuildContext context) {
    return ValueListenableBuilder<int>(
      valueListenable: revision,
      builder: (context, _, __) => childBuilder(context),
    );
  }
}

String _chatMessageStableWidgetKey(ChatMessage message) {
  final id = message.id.trim();
  if (id.isNotEmpty) {
    return '${message.role.name}-id-$id';
  }
  final seq = message.seq;
  if (seq > 0) {
    return '${message.role.name}-seq-$seq';
  }
  return '${message.role.name}-ts-${message.startedAt.microsecondsSinceEpoch}-${identityHashCode(message)}';
}

/// A wrapper widget that provides stable structure for the latest streaming
/// assistant message while allowing it to rebuild on revision changes.
///
/// This widget keeps a consistent `RepaintBoundary` wrapper regardless of the
/// message's `turnDone` state, preventing widget tree structure changes at
/// turn boundaries that cause visual flash. When `isLatestStreaming` is true,
/// the child is wrapped in `ActiveTurnRevisionBuilder` to update on each
/// stream event without rebuilding the entire conversation list.
class _StreamRevisionAwareMessage extends StatefulWidget {
  const _StreamRevisionAwareMessage({
    super.key,
    required this.activeTurnRevision,
    required this.isLatestStreaming,
    required this.message,
    required this.messages,
    required this.messageIndex,
    required this.messageCount,
    required this.compactAssistantHistory,
    required this.performanceProbe,
    required this.onAnswerAsk,
    required this.onStopTurn,
    required this.workspacePath,
    required this.runtimeBaseUrl,
    required this.onRightPanelCommand,
    required this.onOpenArtifact,
    required this.turnChangeControlsForMessage,
    required this.deferLatestAssistantRichContent,
    required this.animateEntrance,
    this.reduceRevealMotion = false,
    this.completedHistoryFinalResponseOnly = false,
    this.completedHistoryWorkSummaryOnly = false,
    this.showCompletedHistoryThinkingBlocks = true,
    this.suppressCompletedAssistantStatusLine = false,
  });

  final ValueListenable<int> activeTurnRevision;
  final bool isLatestStreaming;
  final ChatMessage message;
  final List<ChatMessage> messages;
  final int messageIndex;
  final int messageCount;
  final bool compactAssistantHistory;
  final ChatPerformanceProbe? performanceProbe;
  final Future<void> Function(RuntimeAsk ask, String answer) onAnswerAsk;
  final VoidCallback onStopTurn;
  final String workspacePath;
  final String runtimeBaseUrl;
  final ValueChanged<RightPanelCommand> onRightPanelCommand;
  final Future<void> Function(String path, ArtifactOpenAction action)
      onOpenArtifact;
  final TurnChangeSummaryControls? Function(ChatMessage message)
      turnChangeControlsForMessage;
  final bool deferLatestAssistantRichContent;
  final bool animateEntrance;
  final bool reduceRevealMotion;
  final bool completedHistoryFinalResponseOnly;
  final bool completedHistoryWorkSummaryOnly;
  final bool showCompletedHistoryThinkingBlocks;
  final bool suppressCompletedAssistantStatusLine;

  @override
  State<_StreamRevisionAwareMessage> createState() =>
      _StreamRevisionAwareMessageState();
}

class _StreamRevisionAwareMessageState
    extends State<_StreamRevisionAwareMessage>
    with AutomaticKeepAliveClientMixin {
  @override
  bool get wantKeepAlive {
    // Keep completed (non-streaming) messages alive so scrolling them out of
    // the viewport does not dispose and rebuild their State (and re-run the
    // expensive _MessageView.build per-message work) on scroll-back. The latest
    // streaming message must NOT be kept alive here — it rebuilds on every
    // activeTurnRevision tick and its keep-alive is handled by the surrounding
    // RepaintBoundary + ActiveTurnRevisionBuilder structure.
    return !widget.isLatestStreaming;
  }

  @override
  Widget build(BuildContext context) {
    super.build(context);
    final message = widget.message;
    final messages = widget.messages;
    final isLatestAssistant = message.role == MessageRole.assistant &&
        identical(message, _lastAssistantMessage(messages));
    final isCompletedHistoryWork = chatMessageHasCompletedHistoryWork(message);
    final shouldDeferAssistantRichContent = _shouldDeferAssistantRichContent(
      message: message,
      isLatestAssistant: isLatestAssistant,
      deferLatestAssistantRichContent: widget.deferLatestAssistantRichContent,
    );

    Widget buildRow() {
      return _ConversationEntrance(
        key: widget.key,
        animate: widget.animateEntrance &&
            widget.isLatestStreaming &&
            !isCompletedHistoryWork,
        animateSize: widget.isLatestStreaming,
        child: Center(
          child: ConstrainedBox(
            constraints: const BoxConstraints(maxWidth: 850),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                _MessageView(
                  message: message,
                  messageIndex: widget.messageIndex,
                  performanceProbe: widget.performanceProbe,
                  onAnswerAsk: widget.onAnswerAsk,
                  onStopTurn: widget.onStopTurn,
                  workspacePath: widget.workspacePath,
                  runtimeBaseUrl: widget.runtimeBaseUrl,
                  onShowArtifactInReview: (path) => widget.onRightPanelCommand(
                    RightPanelCommand.openArtifact(path: path),
                  ),
                  onShowFileInReview: (path) => widget.onRightPanelCommand(
                    RightPanelCommand.showReviewFile(path: path),
                  ),
                  onOpenBrowserTarget: (target) => widget.onRightPanelCommand(
                    isHttpUrl(target)
                        ? RightPanelCommand.openUrl(url: target)
                        : RightPanelCommand.openArtifact(
                            path: target,
                            preferredSurface: 'browser',
                          ),
                  ),
                  onOpenArtifact: widget.onOpenArtifact,
                  turnChangeControls:
                      widget.turnChangeControlsForMessage(message),
                  isLatestAssistant: isLatestAssistant,
                  deferLatestAssistantRichContent:
                      shouldDeferAssistantRichContent,
                  reduceRevealMotion: widget.reduceRevealMotion,
                  completedHistoryFinalResponseOnly:
                      widget.completedHistoryFinalResponseOnly,
                  completedHistoryWorkSummaryOnly:
                      widget.completedHistoryWorkSummaryOnly,
                  showCompletedHistoryThinkingBlocks:
                      widget.showCompletedHistoryThinkingBlocks,
                  suppressCompletedAssistantStatusLine:
                      widget.suppressCompletedAssistantStatusLine,
                ),
              ],
            ),
          ),
        ),
      );
    }

    // Use a stable RepaintBoundary wrapper that doesn't change structure at
    // turn boundaries. When streaming, the inner ActiveTurnRevisionBuilder
    // will rebuild the content without changing the outer widget structure.
    return RepaintBoundary(
      child: widget.isLatestStreaming
          ? ActiveTurnRevisionBuilder(
              revision: widget.activeTurnRevision,
              childBuilder: (_) => buildRow(),
            )
          : buildRow(),
    );
  }
}

class _CompletedHistoryTurnView extends StatelessWidget {
  const _CompletedHistoryTurnView({
    super.key,
    required this.turn,
    required this.turnIndex,
    required this.isLatestTurn,
    required this.activeTurnRevision,
    required this.messages,
    required this.compactAssistantHistory,
    required this.performanceProbe,
    required this.onAnswerAsk,
    required this.onStopTurn,
    required this.workspacePath,
    required this.runtimeBaseUrl,
    required this.onRightPanelCommand,
    required this.onOpenArtifact,
    required this.turnChangeControlsForMessage,
    required this.deferLatestAssistantRichContent,
    required this.showCompletedHistoryThinkingBlocks,
  });

  final CompletedHistoryTurn turn;
  final int turnIndex;
  final bool isLatestTurn;
  final ValueListenable<int> activeTurnRevision;
  final List<ChatMessage> messages;
  final bool compactAssistantHistory;
  final ChatPerformanceProbe? performanceProbe;
  final Future<void> Function(RuntimeAsk ask, String answer) onAnswerAsk;
  final VoidCallback onStopTurn;
  final String workspacePath;
  final String runtimeBaseUrl;
  final ValueChanged<RightPanelCommand> onRightPanelCommand;
  final Future<void> Function(String path, ArtifactOpenAction action)
      onOpenArtifact;
  final TurnChangeSummaryControls? Function(ChatMessage message)
      turnChangeControlsForMessage;
  final bool deferLatestAssistantRichContent;
  final bool showCompletedHistoryThinkingBlocks;

  @override
  Widget build(BuildContext context) {
    final children = <Widget>[];
    final user = turn.userMessage;
    if (user != null) {
      children.add(_completedHistoryMessage(user, 0));
    }
    final workedMessages = turn.workedMessages;
    final assistantMessages = turn.assistantMessages
        .where((message) => !workedMessages.contains(message))
        .toList(growable: false);
    final hasSeparateFinalResponse = assistantMessages.isNotEmpty;
    for (var index = 0; index < workedMessages.length; index++) {
      children.add(_completedHistoryMessage(
        workedMessages[index],
        index + 1,
        finalResponseOnly: false,
        workSummaryOnly: hasSeparateFinalResponse,
      ));
    }
    for (var index = 0; index < assistantMessages.length; index++) {
      children.add(_completedHistoryMessage(
        assistantMessages[index],
        workedMessages.length + index + 1,
        finalResponseOnly: true,
        suppressCompletedAssistantStatusLine: true,
      ));
    }

    return _ConversationEntrance(
      animate: false,
      animateSize: false,
      child: Center(
        child: ConstrainedBox(
          constraints: const BoxConstraints(maxWidth: 850),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: children,
          ),
        ),
      ),
    );
  }

  Widget _completedHistoryMessage(
    ChatMessage message,
    int localIndex, {
    bool finalResponseOnly = true,
    bool workSummaryOnly = false,
    bool suppressCompletedAssistantStatusLine = false,
  }) {
    // When the message has completed work (tool calls, workforce, etc.), show
    // the full activity transcript including tool calls and reasoning. Only
    // hide work for pure-text assistant messages that only have a final
    // response.
    final shouldShowFinalResponseOnly = finalResponseOnly;
    final globalIndex = messages.indexOf(message);
    final messageIndex = globalIndex >= 0 ? globalIndex : localIndex;
    return _StreamRevisionAwareMessage(
      key: ValueKey(
        'completed-history-message-${_chatMessageStableWidgetKey(message)}',
      ),
      activeTurnRevision: activeTurnRevision,
      isLatestStreaming: false,
      message: message,
      messages: messages,
      messageIndex: messageIndex,
      messageCount: messages.length,
      compactAssistantHistory: compactAssistantHistory,
      performanceProbe: performanceProbe,
      onAnswerAsk: onAnswerAsk,
      onStopTurn: onStopTurn,
      workspacePath: workspacePath,
      runtimeBaseUrl: runtimeBaseUrl,
      onRightPanelCommand: onRightPanelCommand,
      onOpenArtifact: onOpenArtifact,
      turnChangeControlsForMessage: turnChangeControlsForMessage,
      deferLatestAssistantRichContent: deferLatestAssistantRichContent,
      animateEntrance: false,
      completedHistoryFinalResponseOnly: shouldShowFinalResponseOnly,
      completedHistoryWorkSummaryOnly: workSummaryOnly,
      showCompletedHistoryThinkingBlocks:
          isLatestTurn && showCompletedHistoryThinkingBlocks,
      suppressCompletedAssistantStatusLine:
          suppressCompletedAssistantStatusLine,
    );
  }
}

@visibleForTesting
class ConversationSurfaceTestHarness extends StatefulWidget {
  const ConversationSurfaceTestHarness({
    super.key,
    required this.messages,
    this.compactAssistantHistory = false,
    this.completedHistoryReplay = false,
    this.workspacePath = '',
    this.hydrating = false,
    this.running = false,
    this.deferLatestAssistantRichContent = false,
    this.loadingOlderActivity = false,
    this.onLoadOlderActivity,
  });

  final List<ChatMessage> messages;
  final bool compactAssistantHistory;
  final bool completedHistoryReplay;
  final String workspacePath;
  final bool hydrating;
  final bool running;
  final bool deferLatestAssistantRichContent;
  final bool loadingOlderActivity;
  final VoidCallback? onLoadOlderActivity;

  @override
  State<ConversationSurfaceTestHarness> createState() =>
      _ConversationSurfaceTestHarnessState();
}

class _ConversationSurfaceTestHarnessState
    extends State<ConversationSurfaceTestHarness> {
  final _scrollController = ScrollController();
  final _revision = ValueNotifier<int>(0);

  @override
  void dispose() {
    _scrollController.dispose();
    _revision.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    return MaterialApp(
      home: Scaffold(
        body: _TasteCodeConversationSurface(
          chatId: 'test-chat',
          hydrationError: null,
          hydrating: widget.hydrating,
          running: widget.running,
          messages: widget.messages,
          compactAssistantHistory: widget.compactAssistantHistory,
          completedHistoryReplay: widget.completedHistoryReplay,
          activeTurnRevision: _revision,
          scrollController: _scrollController,
          showScrollToBottomButton: false,
          workspacePath: widget.workspacePath,
          runtimeBaseUrl: '',
          onAnswerAsk: (_, __) async {},
          onStopTurn: () {},
          onScrollToBottom: () {},
          onRightPanelCommand: (_) {},
          onOpenArtifact: (_, __) async {},
          turnChangeControlsForMessage: (_) => null,
          deferLatestAssistantRichContent:
              widget.deferLatestAssistantRichContent,
          loadingOlderActivity: widget.loadingOlderActivity,
          onLoadOlderActivity: widget.onLoadOlderActivity,
        ),
      ),
    );
  }
}

List<ChatMessage> _conversationMessagesInDisplayOrder(
  List<ChatMessage> messages,
) {
  if (messages.length < 2) {
    return messages;
  }
  if (chatMessageOrderSummary(messages).inDisplayOrder) {
    return messages;
  }
  final ordered = messages.toList(growable: false);
  ordered.sort(compareChatMessagesForDisplayOrder);
  return ordered;
}

List<ChatMessage> _dedupedConversationStatusOnlyAssistantBlocks(
  List<ChatMessage> messages,
) {
  if (messages.length < 2) {
    return messages;
  }
  final hidden = <ChatMessage>{};
  for (var index = 0; index < messages.length; index++) {
    final message = messages[index];
    if (!_isStatusOnlyRunningAssistantBlock(message)) {
      continue;
    }

    // A status-only assistant block is just the transient "Thinking…" surface
    // for an active turn. If a user message appears after it before any
    // assistant content appears, the placeholder no longer belongs to the
    // current visible turn. Keeping it makes the UI look like "Thinking…" is
    // attached above the user's newly-sent message.
    if (_nextUserMessageBeforeAssistant(messages, index + 1) != null) {
      hidden.add(message);
      continue;
    }

    final laterAssistant = _nextAssistantMessageInSameTurn(messages, index + 1);
    if (laterAssistant != null) {
      hidden.add(message);
    }
  }
  for (var index = 0; index < messages.length; index++) {
    final message = messages[index];
    if (hidden.contains(message) || message.role != MessageRole.assistant) {
      continue;
    }
    final laterAssistant = _nextAssistantMessageInSameTurn(messages, index + 1);
    if (laterAssistant == null || hidden.contains(laterAssistant)) {
      continue;
    }
    if (_assistantMessageDuplicatesLaterRunningTurn(message, laterAssistant)) {
      hidden.add(message);
    }
  }
  if (hidden.isEmpty) {
    return messages;
  }
  return messages
      .where((message) => !hidden.contains(message))
      .toList(growable: false);
}

ChatMessage? _nextUserMessageBeforeAssistant(
  List<ChatMessage> messages,
  int startIndex,
) {
  for (var index = startIndex; index < messages.length; index++) {
    final message = messages[index];
    if (message.role == MessageRole.assistant) {
      return null;
    }
    if (message.role == MessageRole.user) {
      return message;
    }
  }
  return null;
}

ChatMessage? _nextAssistantMessageInSameTurn(
  List<ChatMessage> messages,
  int startIndex,
) {
  for (var index = startIndex; index < messages.length; index++) {
    final message = messages[index];
    if (message.role == MessageRole.user) {
      return null;
    }
    if (message.role == MessageRole.assistant) {
      return message;
    }
  }
  return null;
}

bool _isStatusOnlyRunningAssistantBlock(ChatMessage message) {
  if (message.role != MessageRole.assistant || message.turnDone) {
    return false;
  }
  if (message.text.trim().isNotEmpty ||
      message.reasoningText.trim().isNotEmpty ||
      message.asks.isNotEmpty ||
      message.tools.isNotEmpty ||
      (message.workforce != null && !message.workforce!.isEmpty) ||
      message.turnSummary != null) {
    return false;
  }
  if (message.elements.isEmpty) {
    return true;
  }
  return _turnIsAwaitingFirstContent(message.displayElements);
}

bool _assistantMessageDuplicatesLaterRunningTurn(
  ChatMessage message,
  ChatMessage later,
) {
  if (message.role != MessageRole.assistant ||
      later.role != MessageRole.assistant ||
      later.turnDone) {
    return false;
  }
  final laterLooksActive = later.activity.trim().isNotEmpty ||
      later.tools.values.toList().any((tool) => tool.running);
  if (!laterLooksActive) {
    return false;
  }
  final textMatches = _assistantDisplayTextOverlaps(message, later);
  if (!textMatches) {
    return false;
  }
  final reasoningMatches = _assistantReasoningOverlaps(message, later);
  return reasoningMatches ||
      message.reasoningText.trim().isEmpty ||
      later.reasoningText.trim().isEmpty;
}

bool _assistantDisplayTextOverlaps(ChatMessage a, ChatMessage b) {
  final aText = _assistantRenderableText(a);
  final bText = _assistantRenderableText(b);
  return aText.isNotEmpty &&
      bText.isNotEmpty &&
      (aText == bText || aText.startsWith(bText) || bText.startsWith(aText));
}

bool _assistantReasoningOverlaps(ChatMessage a, ChatMessage b) {
  final aReasoning = a.reasoningText.trim();
  final bReasoning = b.reasoningText.trim();
  return aReasoning.isNotEmpty &&
      bReasoning.isNotEmpty &&
      (aReasoning == bReasoning ||
          aReasoning.startsWith(bReasoning) ||
          bReasoning.startsWith(aReasoning));
}

String _assistantRenderableText(ChatMessage message) {
  final text = message.displayElements
      .where((element) => element.kind == ConversationElementKind.text)
      .map((element) => element.text.trim())
      .where((text) => text.isNotEmpty)
      .join('\n')
      .trim();
  return text.isNotEmpty ? text : message.text.trim();
}

class _TasteCodeConversationSurface extends StatefulWidget {
  const _TasteCodeConversationSurface({
    required this.chatId,
    required this.hydrationError,
    required this.hydrating,
    required this.running,
    required this.messages,
    this.compactAssistantHistory = false,
    this.completedHistoryReplay = false,
    required this.activeTurnRevision,
    required this.scrollController,
    required this.showScrollToBottomButton,
    required this.workspacePath,
    required this.runtimeBaseUrl,
    required this.onAnswerAsk,
    required this.onStopTurn,
    required this.onScrollToBottom,
    required this.onRightPanelCommand,
    required this.onOpenArtifact,
    required this.turnChangeControlsForMessage,
    this.performanceProbe,
    this.deferLatestAssistantRichContent = false,
    this.reduceRevealMotion = false,
    this.showCompletedHistoryThinkingBlocks = true,
    this.hasMoreBefore = false,
    this.loadingEarlierMessages = false,
    this.onLoadEarlierMessages,
    this.loadingOlderActivity = false,
    this.onLoadOlderActivity,
  });

  final String chatId;
  final String? hydrationError;
  final bool hydrating;
  final bool running;
  final List<ChatMessage> messages;
  final bool compactAssistantHistory;
  final bool completedHistoryReplay;
  final ValueListenable<int> activeTurnRevision;
  final ScrollController scrollController;
  final bool showScrollToBottomButton;
  final String workspacePath;
  final String runtimeBaseUrl;
  final Future<void> Function(RuntimeAsk ask, String answer) onAnswerAsk;
  final VoidCallback onStopTurn;
  final VoidCallback onScrollToBottom;
  final ValueChanged<RightPanelCommand> onRightPanelCommand;
  final Future<void> Function(String path, ArtifactOpenAction action)
      onOpenArtifact;
  final TurnChangeSummaryControls? Function(ChatMessage message)
      turnChangeControlsForMessage;
  final ChatPerformanceProbe? performanceProbe;
  final bool deferLatestAssistantRichContent;
  final bool reduceRevealMotion;
  final bool showCompletedHistoryThinkingBlocks;
  final bool hasMoreBefore;
  final bool loadingEarlierMessages;
  final VoidCallback? onLoadEarlierMessages;
  final bool loadingOlderActivity;
  final VoidCallback? onLoadOlderActivity;

  @override
  State<_TasteCodeConversationSurface> createState() =>
      _TasteCodeConversationSurfaceState();
}

class _TasteCodeConversationSurfaceState
    extends State<_TasteCodeConversationSurface> {
  int _renderWindow = _kInitialConversationRenderMessageWindow;
  String _olderActivityLoadRequestedCursor = '';

  List<ChatMessage> get _orderedMessages =>
      _conversationMessagesInDisplayOrder(widget.messages);

  @override
  void initState() {
    super.initState();
    widget.scrollController.addListener(_maybeRevealEarlierRenderedMessages);
  }

  @override
  void didUpdateWidget(covariant _TasteCodeConversationSurface oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (!identical(oldWidget.scrollController, widget.scrollController)) {
      oldWidget.scrollController
          .removeListener(_maybeRevealEarlierRenderedMessages);
      widget.scrollController.addListener(_maybeRevealEarlierRenderedMessages);
    }
    if (oldWidget.chatId != widget.chatId) {
      _renderWindow = _kInitialConversationRenderMessageWindow;
      return;
    }
    if (widget.messages.length < oldWidget.messages.length &&
        _renderWindow > _kInitialConversationRenderMessageWindow) {
      _renderWindow = _kInitialConversationRenderMessageWindow;
    }
  }

  @override
  void dispose() {
    widget.scrollController.removeListener(_maybeRevealEarlierRenderedMessages);
    super.dispose();
  }

  /// Returns the message index for a given list item index, accounting for any
  /// leading lazy-render and backend "Load earlier messages" slots.
  int _messageIndex({
    required int listIndex,
    required int leadingControlSlots,
    required int skippedMessageCount,
  }) =>
      listIndex - leadingControlSlots + skippedMessageCount;

  void _maybeRevealEarlierRenderedMessages() {
    if (!widget.scrollController.hasClients || !mounted) {
      return;
    }
    final position = widget.scrollController.position;
    if (position.pixels > position.minScrollExtent + 360) {
      return;
    }
    _maybeLoadOlderActivityFromScroll();
    _revealEarlierRenderedMessages();
  }

  void _maybeLoadOlderActivityFromScroll() {
    if (widget.loadingOlderActivity || widget.onLoadOlderActivity == null) {
      return;
    }
    var nextCursor = '';
    for (final message in widget.messages.reversed) {
      final activity = message.pagedActivity;
      if (activity == null || !activity.hasOlderActivity) {
        continue;
      }
      final cursor = activity.olderActivityCursor.trim();
      if (cursor.isNotEmpty) {
        nextCursor = cursor;
        break;
      }
    }
    if (nextCursor.isEmpty || nextCursor == _olderActivityLoadRequestedCursor) {
      return;
    }
    _olderActivityLoadRequestedCursor = nextCursor;
    widget.onLoadOlderActivity!();
  }

  void _revealEarlierRenderedMessages() {
    final visibleCount = _dedupedConversationStatusOnlyAssistantBlocks(
      _orderedMessages,
    ).length;
    if (visibleCount <= _renderWindow) {
      return;
    }
    setState(() {
      _renderWindow = math.min(
        visibleCount,
        _renderWindow + _kConversationRenderMessageWindowIncrement,
      );
    });
  }

  @override
  Widget build(BuildContext context) {
    widget.performanceProbe?.recordConversationSurfaceBuild(
      messageCount: widget.messages.length,
    );
    assert(() {
      final summary = chatMessageOrderSummary(widget.messages);
      if (!summary.inDisplayOrder) {
        debugPrint(
          '[TasteCode ChatOrder] ConversationSurface.render chat=${widget.chatId} '
          '$summary trace=${chatMessageOrderTrace(widget.messages)}',
        );
      }
      return true;
    }());
    final error = widget.hydrationError;
    if (error != null) {
      return _TasteCodeConversationStatus(
        title: 'Couldn’t load conversation details.',
        detail: error,
      );
    }
    if ((widget.hydrating || widget.running) && widget.messages.isEmpty) {
      return const _TasteCodeConversationStatus(
        title: 'Loading conversation details…',
        loading: true,
      );
    }
    if (widget.messages.isEmpty) {
      return const _TasteCodeConversationStatus(
        title: 'Start a TasteCode turn or run a slash command.',
      );
    }
    final palette = context.tcPalette;
    final orderedMessages = _orderedMessages;
    final allVisibleMessages = _dedupedConversationStatusOnlyAssistantBlocks(
      orderedMessages,
    );
    final windowedMessageCount =
        allVisibleMessages.length > _kConversationRenderWindowThreshold
            ? math.min(_renderWindow, allVisibleMessages.length)
            : allVisibleMessages.length;
    final skippedMessageCount =
        allVisibleMessages.length - windowedMessageCount;
    final visibleMessages = skippedMessageCount > 0
        ? allVisibleMessages.sublist(skippedMessageCount)
        : allVisibleMessages;
    final messageIndexes = _messageIndexes(allVisibleMessages);
    // Do not eagerly group a very large running background chat into completed
    // history turns. The latest live turn needs to become visible immediately;
    // older turns can be rendered incrementally by the window above.
    final allowCompletedHistoryTurns = skippedMessageCount == 0;
    final completedHistoryTurns = allowCompletedHistoryTurns &&
            (widget.completedHistoryReplay ||
                (!widget.running &&
                    widget.compactAssistantHistory &&
                    _shouldCompactCompletedAssistantHistory(
                      compactAssistantHistory: widget.compactAssistantHistory,
                      messages: visibleMessages,
                    )))
        ? completedHistoryTurnsForMessages(visibleMessages)
        : const <CompletedHistoryTurn>[];
    final renderCompletedHistoryTurns = completedHistoryTurns.isNotEmpty;
    final showRevealEarlierRendered = skippedMessageCount > 0;
    final showRunningIndicator = widget.running &&
        !_latestVisibleAssistantShowsInlineThinkingDots(allVisibleMessages);
    final hasOlderActivity = widget.messages.any((message) {
      final activity = message.pagedActivity;
      return activity != null && activity.hasOlderActivity;
    });
    final leadingControlSlots = (widget.hasMoreBefore ? 1 : 0) +
        (hasOlderActivity ? 1 : 0) +
        (showRevealEarlierRendered ? 1 : 0);
    final contentItemCount = renderCompletedHistoryTurns
        ? completedHistoryTurns.length
        : visibleMessages.length;
    final itemCount =
        contentItemCount + leadingControlSlots + (showRunningIndicator ? 1 : 0);
    return Container(
      color: palette.conversationBackground,
      child: Stack(
        children: [
          Column(
            children: [
              Expanded(
                child: _SmoothHistoryReveal(
                  enabled: widget.hydrating && widget.messages.isEmpty,
                  revealKey: ValueKey(
                    'conversation-list-${widget.chatId}-${widget.messages.length}-${widget.hydrating ? 'loading' : 'ready'}',
                  ),
                  child: ListView.builder(
                    key: ValueKey('conversation-list-${widget.chatId}'),
                    controller: widget.scrollController,
                    cacheExtent:
                        widget.deferLatestAssistantRichContent ? 300 : 1200,
                    // Enable keep-alives so _StreamRevisionAwareMessage can opt
                    // in via AutomaticKeepAliveClientMixin for completed rows;
                    // rows without the mixin default to not kept alive.
                    addAutomaticKeepAlives: true,
                    addRepaintBoundaries: true,
                    addSemanticIndexes: false,
                    padding: EdgeInsets.fromLTRB(
                      isMobileLayout(context) ? 14 : 24,
                      isMobileLayout(context) ? 16 : 26,
                      isMobileLayout(context) ? 14 : 24,
                      isMobileLayout(context) ? 76 : 88,
                    ),
                    itemCount: itemCount,
                    itemBuilder: (context, listIndex) {
                      var controlIndex = listIndex;
                      if (widget.hasMoreBefore) {
                        if (controlIndex == 0) {
                          return _LoadEarlierMessagesBanner(
                            loading: widget.loadingEarlierMessages,
                            onLoad: widget.onLoadEarlierMessages ?? () {},
                          );
                        }
                        controlIndex -= 1;
                      }
                      if (hasOlderActivity) {
                        if (controlIndex == 0) {
                          return _LoadEarlierMessagesBanner(
                            label: 'Load older running activity',
                            loadingLabel: 'Loading older activity…',
                            loading: widget.loadingOlderActivity,
                            onLoad: widget.onLoadOlderActivity ?? () {},
                          );
                        }
                        controlIndex -= 1;
                      }
                      if (showRevealEarlierRendered) {
                        if (controlIndex == 0) {
                          return _RevealEarlierRenderedMessagesBanner(
                            hiddenCount: skippedMessageCount,
                            onReveal: _revealEarlierRenderedMessages,
                          );
                        }
                        controlIndex -= 1;
                      }
                      if (showRunningIndicator &&
                          controlIndex >= contentItemCount) {
                        return const _ConversationRunningDots();
                      }
                      if (renderCompletedHistoryTurns) {
                        final turnIndex = controlIndex;
                        final turn = completedHistoryTurns[turnIndex];
                        final turnMessage = turn.userMessage ??
                            (turn.assistantMessages.isNotEmpty
                                ? turn.assistantMessages.first
                                : null);
                        final turnKey = turnMessage == null
                            ? 'empty-$turnIndex'
                            : _chatMessageStableWidgetKey(turnMessage);
                        return _CompletedHistoryTurnView(
                          key: ValueKey(
                              'completed-history-turn-${widget.chatId}-$turnKey'),
                          turn: turn,
                          turnIndex: turnIndex,
                          isLatestTurn:
                              turnIndex == completedHistoryTurns.length - 1,
                          activeTurnRevision: widget.activeTurnRevision,
                          messages: widget.messages,
                          compactAssistantHistory:
                              widget.compactAssistantHistory,
                          performanceProbe: widget.performanceProbe,
                          onAnswerAsk: widget.onAnswerAsk,
                          onStopTurn: widget.onStopTurn,
                          workspacePath: widget.workspacePath,
                          runtimeBaseUrl: widget.runtimeBaseUrl,
                          onRightPanelCommand: widget.onRightPanelCommand,
                          onOpenArtifact: widget.onOpenArtifact,
                          turnChangeControlsForMessage:
                              widget.turnChangeControlsForMessage,
                          deferLatestAssistantRichContent:
                              widget.deferLatestAssistantRichContent,
                          showCompletedHistoryThinkingBlocks:
                              widget.showCompletedHistoryThinkingBlocks,
                        );
                      }
                      final index = _messageIndex(
                        listIndex: listIndex,
                        leadingControlSlots: leadingControlSlots,
                        skippedMessageCount: skippedMessageCount,
                      );
                      final message = allVisibleMessages[index];
                      final messageIndex = messageIndexes[message] ?? index;
                      final isLatestAssistant =
                          message.role == MessageRole.assistant &&
                              index == allVisibleMessages.length - 1;
                      final messageKey = ValueKey(
                        'chat-message-${widget.chatId}-${_chatMessageStableWidgetKey(message)}',
                      );
                      return _StreamRevisionAwareMessage(
                        key: messageKey,
                        activeTurnRevision: widget.activeTurnRevision,
                        isLatestStreaming:
                            isLatestAssistant && !message.turnDone,
                        message: message,
                        messages: widget.messages,
                        messageIndex: messageIndex,
                        messageCount: widget.messages.length,
                        compactAssistantHistory: widget.compactAssistantHistory,
                        performanceProbe: widget.performanceProbe,
                        onAnswerAsk: widget.onAnswerAsk,
                        onStopTurn: widget.onStopTurn,
                        workspacePath: widget.workspacePath,
                        runtimeBaseUrl: widget.runtimeBaseUrl,
                        onRightPanelCommand: widget.onRightPanelCommand,
                        onOpenArtifact: widget.onOpenArtifact,
                        turnChangeControlsForMessage:
                            widget.turnChangeControlsForMessage,
                        deferLatestAssistantRichContent:
                            widget.deferLatestAssistantRichContent,
                        reduceRevealMotion: widget.reduceRevealMotion,
                        animateEntrance: false,
                        showCompletedHistoryThinkingBlocks:
                            widget.showCompletedHistoryThinkingBlocks,
                      );
                    },
                  ),
                ),
              ),
            ],
          ),
          if (widget.hydrating)
            Positioned(
              left: 0,
              right: 0,
              top: isMobileLayout(context) ? 10 : 14,
              child: const IgnorePointer(
                child: Center(
                  child: _ChatHistoryLoadingCycle(
                    label: 'Refreshing chat history',
                    compact: true,
                  ),
                ),
              ),
            ),
          Positioned(
            left: 0,
            right: 0,
            bottom: isMobileLayout(context) ? 14 : 18,
            child: IgnorePointer(
              ignoring: !widget.showScrollToBottomButton,
              child: AnimatedSlide(
                offset: widget.showScrollToBottomButton
                    ? Offset.zero
                    : const Offset(0, 0.34),
                duration: const Duration(milliseconds: 180),
                curve: Curves.easeOutCubic,
                child: AnimatedScale(
                  scale: widget.showScrollToBottomButton ? 1 : 0.96,
                  duration: const Duration(milliseconds: 180),
                  curve: Curves.easeOutCubic,
                  child: AnimatedOpacity(
                    opacity: widget.showScrollToBottomButton ? 1 : 0,
                    duration: const Duration(milliseconds: 150),
                    curve: Curves.easeOutCubic,
                    child: Center(
                      child: _ScrollToBottomButton(
                        onPressed: widget.onScrollToBottom,
                      ),
                    ),
                  ),
                ),
              ),
            ),
          ),
        ],
      ),
    );
  }
}

Map<ChatMessage, int> _messageIndexes(
  List<ChatMessage> messages,
) {
  final indexes = Map<ChatMessage, int>.identity();
  for (var index = 0; index < messages.length; index++) {
    indexes[messages[index]] = index;
  }
  return indexes;
}

bool _latestVisibleAssistantShowsInlineThinkingDots(
  List<ChatMessage> messages,
) {
  final latestAssistant = _lastAssistantMessage(messages);
  if (latestAssistant == null || latestAssistant.turnDone) {
    return false;
  }
  if (latestAssistant.role != MessageRole.assistant) {
    return false;
  }
  return _turnIsAwaitingFirstContent(latestAssistant.displayElements) &&
      latestAssistant.tools.isEmpty &&
      latestAssistant.asks.isEmpty &&
      latestAssistant.reasoningText.trim().isEmpty;
}

bool _shouldCompactCompletedAssistantHistory({
  required bool compactAssistantHistory,
  required List<ChatMessage> messages,
}) {
  if (!compactAssistantHistory || messages.length < 2) {
    return false;
  }
  return messages.any((message) =>
      message.role == MessageRole.assistant &&
      message.turnDone &&
      chatMessageHasCompletedHistoryWork(message));
}

/// A banner shown above locally windowed messages. This reveals messages that
/// are already in memory without forcing the whole conversation to build at
/// once, which keeps reopened/background chats with huge turn loops responsive.
class _RevealEarlierRenderedMessagesBanner extends StatelessWidget {
  const _RevealEarlierRenderedMessagesBanner({
    required this.hiddenCount,
    required this.onReveal,
  });

  final int hiddenCount;
  final VoidCallback onReveal;

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;
    return Padding(
      padding: const EdgeInsets.only(bottom: 12),
      child: Center(
        child: SizedBox(
          width: 220,
          child: OutlinedButton.icon(
            onPressed: onReveal,
            icon: Icon(
              Icons.unfold_more_rounded,
              size: 16,
              color: palette.neutralActive,
            ),
            label: Text(
              'Show earlier rendered ($hiddenCount)',
              style: TextStyle(
                color: palette.neutralActive,
                fontSize: 12,
                fontWeight: tcAppStrongFontWeight,
              ),
            ),
            style: OutlinedButton.styleFrom(
              side: BorderSide(color: palette.line),
              shape: RoundedRectangleBorder(
                borderRadius: BorderRadius.circular(999),
              ),
              padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 8),
            ),
          ),
        ),
      ),
    );
  }
}

/// A banner shown at the top of a windowed conversation list when there are
/// earlier messages available to load.
class _LoadEarlierMessagesBanner extends StatelessWidget {
  const _LoadEarlierMessagesBanner({
    required this.loading,
    required this.onLoad,
    this.label = 'Load earlier messages',
    this.loadingLabel = 'Loading earlier…',
  });

  final bool loading;
  final VoidCallback onLoad;
  final String label;
  final String loadingLabel;

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;
    return Padding(
      padding: const EdgeInsets.only(bottom: 12),
      child: Center(
        child: SizedBox(
          width: 200,
          child: OutlinedButton.icon(
            onPressed: loading ? null : onLoad,
            icon: AnimatedSwitcher(
              duration: const Duration(milliseconds: 180),
              switchInCurve: Curves.easeOutCubic,
              switchOutCurve: Curves.easeInCubic,
              child: loading
                  ? SizedBox(
                      key: const ValueKey('load-earlier-cycle'),
                      width: 16,
                      height: 16,
                      child: _ChatHistoryLoadingCycle(
                        color: palette.neutralActive,
                        compact: true,
                        showBackground: false,
                      ),
                    )
                  : Icon(
                      Icons.history,
                      key: const ValueKey('load-earlier-icon'),
                      size: 16,
                      color: palette.neutralActive,
                    ),
            ),
            label: AnimatedSwitcher(
              duration: const Duration(milliseconds: 180),
              switchInCurve: Curves.easeOutCubic,
              switchOutCurve: Curves.easeInCubic,
              child: Text(
                loading ? loadingLabel : label,
                key: ValueKey(loading),
                style: TextStyle(
                  color: palette.neutralActive,
                  fontSize: 12,
                  fontWeight: tcAppStrongFontWeight,
                ),
              ),
            ),
            style: OutlinedButton.styleFrom(
              side: BorderSide(color: palette.line),
              shape: RoundedRectangleBorder(
                borderRadius: BorderRadius.circular(999),
              ),
              padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 8),
            ),
          ),
        ),
      ),
    );
  }
}

class _ConversationRunningDots extends StatefulWidget {
  const _ConversationRunningDots();

  @override
  State<_ConversationRunningDots> createState() =>
      _ConversationRunningDotsState();
}

class _ConversationRunningDotsState extends State<_ConversationRunningDots>
    with SingleTickerProviderStateMixin {
  late final AnimationController _controller;

  @override
  void initState() {
    super.initState();
    _controller = AnimationController(
      vsync: this,
      duration: const Duration(milliseconds: 960),
    )..repeat();
  }

  @override
  void dispose() {
    _controller.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;
    return RepaintBoundary(
      child: Center(
        child: ConstrainedBox(
          constraints: const BoxConstraints(maxWidth: 850),
          child: Align(
            alignment: Alignment.centerLeft,
            child: Padding(
              padding: const EdgeInsets.only(top: 0, bottom: 10),
              child: Semantics(
                label: 'Chat conversation is running',
                liveRegion: true,
                child: Padding(
                  padding: const EdgeInsets.symmetric(
                    horizontal: 10,
                    vertical: 5,
                  ),
                  child: AnimatedBuilder(
                    animation: _controller,
                    builder: (context, _) {
                      return Row(
                        mainAxisSize: MainAxisSize.min,
                        children: List.generate(3, (index) {
                          final phase = (_controller.value + index / 3) % 1;
                          final eased = Curves.easeInOutSine.transform(
                            phase < 0.5 ? phase * 2 : (1 - phase) * 2,
                          );
                          return Padding(
                            padding: EdgeInsets.only(left: index == 0 ? 0 : 4),
                            child: Transform.translate(
                              offset: Offset(0, -2 * eased),
                              child: Opacity(
                                opacity: 0.38 + (0.62 * eased),
                                child: Container(
                                  width: 4.5,
                                  height: 4.5,
                                  decoration: BoxDecoration(
                                    shape: BoxShape.circle,
                                    color: palette.neutralActive,
                                  ),
                                ),
                              ),
                            ),
                          );
                        }),
                      );
                    },
                  ),
                ),
              ),
            ),
          ),
        ),
      ),
    );
  }
}

class _ScrollToBottomButton extends StatelessWidget {
  const _ScrollToBottomButton({required this.onPressed});

  final VoidCallback onPressed;

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;
    return Tooltip(
      message: 'Jump to latest message',
      child: Material(
        color: palette.elevatedPanel,
        elevation: palette.darkPanels ? 0 : 8,
        shadowColor: palette.shadow,
        borderRadius: BorderRadius.circular(999),
        child: InkWell(
          borderRadius: BorderRadius.circular(999),
          onTap: onPressed,
          child: Container(
            height: 34,
            padding: const EdgeInsets.symmetric(horizontal: 12),
            decoration: BoxDecoration(
              borderRadius: BorderRadius.circular(999),
              border: Border.all(color: palette.line),
            ),
            child: Row(
              mainAxisSize: MainAxisSize.min,
              children: [
                Icon(Icons.keyboard_arrow_down,
                    size: 18, color: palette.neutralActive),
                const SizedBox(width: 4),
                Text(
                  'Latest',
                  style: TextStyle(
                    color: palette.neutralActive,
                    fontSize: 12,
                    fontWeight: tcAppStrongFontWeight,
                  ),
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }
}

class _SmoothHistoryReveal extends StatelessWidget {
  const _SmoothHistoryReveal({
    required this.revealKey,
    required this.child,
    this.enabled = false,
  });

  final Key revealKey;
  final Widget child;
  final bool enabled;

  @override
  Widget build(BuildContext context) {
    if (!enabled) {
      return KeyedSubtree(
        key: revealKey,
        child: child,
      );
    }
    return AnimatedSwitcher(
      duration: const Duration(milliseconds: 260),
      switchInCurve: Curves.easeOutCubic,
      switchOutCurve: Curves.easeInCubic,
      transitionBuilder: (child, animation) {
        final curved = CurvedAnimation(
          parent: animation,
          curve: Curves.easeOutCubic,
        );
        return FadeTransition(
          opacity: curved,
          child: SlideTransition(
            position: Tween<Offset>(
              begin: const Offset(0, 0.012),
              end: Offset.zero,
            ).animate(curved),
            child: child,
          ),
        );
      },
      child: KeyedSubtree(
        key: revealKey,
        child: child,
      ),
    );
  }
}

class _ChatHistoryLoadingCycle extends StatefulWidget {
  const _ChatHistoryLoadingCycle({
    this.label = '',
    this.color,
    this.compact = false,
    this.showBackground = true,
  });

  final String label;
  final Color? color;
  final bool compact;
  final bool showBackground;

  @override
  State<_ChatHistoryLoadingCycle> createState() =>
      _ChatHistoryLoadingCycleState();
}

class _ChatHistoryLoadingCycleState extends State<_ChatHistoryLoadingCycle>
    with SingleTickerProviderStateMixin {
  static const _cycleDuration = Duration(milliseconds: 6000);

  late final AnimationController _controller;

  @override
  void initState() {
    super.initState();
    _controller = AnimationController(
      vsync: this,
      duration: _cycleDuration,
    )..repeat();
  }

  @override
  void dispose() {
    _controller.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;
    final color = widget.color ?? palette.blue;
    final dotSize = widget.compact ? 4.0 : 6.0;
    final ringSize = widget.compact ? 16.0 : 34.0;
    final ring = SizedBox(
      width: ringSize,
      height: ringSize,
      child: AnimatedBuilder(
        animation: _controller,
        builder: (context, _) {
          final t = _controller.value;
          return Stack(
            alignment: Alignment.center,
            children: [
              Transform.rotate(
                angle: t * math.pi * 2,
                child: CustomPaint(
                  size: Size.square(ringSize),
                  painter: _ChatHistoryLoadingRingPainter(
                    color: color,
                    progress: t,
                    strokeWidth: widget.compact ? 2 : 2.6,
                  ),
                ),
              ),
              Row(
                mainAxisSize: MainAxisSize.min,
                children: List.generate(3, (index) {
                  final wave = math.sin((t * math.pi * 2) + index * 0.72);
                  final opacity = 0.38 + ((wave + 1) / 2) * 0.52;
                  final scale = 0.82 + ((wave + 1) / 2) * 0.26;
                  return Padding(
                    padding: EdgeInsets.symmetric(horizontal: dotSize * 0.22),
                    child: Transform.scale(
                      scale: scale,
                      child: Container(
                        width: dotSize,
                        height: dotSize,
                        decoration: BoxDecoration(
                          color: color.withValues(alpha: opacity),
                          shape: BoxShape.circle,
                        ),
                      ),
                    ),
                  );
                }),
              ),
            ],
          );
        },
      ),
    );
    if (widget.label.trim().isEmpty) {
      return ring;
    }
    final content = Row(
      mainAxisSize: MainAxisSize.min,
      children: [
        ring,
        const SizedBox(width: 10),
        Text(
          widget.label,
          style: TextStyle(
            color: palette.muted,
            fontSize: widget.compact ? 12 : 13,
            fontWeight: tcAppStrongFontWeight,
          ),
        ),
      ],
    );
    if (!widget.showBackground) {
      return content;
    }
    return DecoratedBox(
      decoration: BoxDecoration(
        color: palette.elevatedPanel.withValues(alpha: 0.88),
        borderRadius: BorderRadius.circular(999),
        border: Border.all(color: palette.line.withValues(alpha: 0.65)),
        boxShadow: [
          BoxShadow(
            color: Colors.black
                .withValues(alpha: palette.darkPanels ? 0.24 : 0.08),
            blurRadius: 18,
            offset: const Offset(0, 8),
          ),
        ],
      ),
      child: Padding(
        padding: EdgeInsets.symmetric(
          horizontal: widget.compact ? 10 : 14,
          vertical: widget.compact ? 7 : 10,
        ),
        child: content,
      ),
    );
  }
}

class _ChatHistoryLoadingRingPainter extends CustomPainter {
  const _ChatHistoryLoadingRingPainter({
    required this.color,
    required this.progress,
    required this.strokeWidth,
  });

  final Color color;
  final double progress;
  final double strokeWidth;

  @override
  void paint(Canvas canvas, Size size) {
    final rect = Offset.zero & size;
    final paint = Paint()
      ..style = PaintingStyle.stroke
      ..strokeWidth = strokeWidth
      ..strokeCap = StrokeCap.round
      ..shader = SweepGradient(
        startAngle: 0,
        endAngle: math.pi * 2,
        colors: [
          color.withValues(alpha: 0),
          color.withValues(alpha: 0.26),
          color.withValues(alpha: 0.92),
          color.withValues(alpha: 0),
        ],
        stops: const [0, 0.35, 0.72, 1],
        transform: GradientRotation(progress * math.pi * 2),
      ).createShader(rect);
    final inset = strokeWidth / 2;
    canvas.drawArc(
      Rect.fromLTWH(
        inset,
        inset,
        size.width - strokeWidth,
        size.height - strokeWidth,
      ),
      -math.pi / 2,
      math.pi * 1.55,
      false,
      paint,
    );
  }

  @override
  bool shouldRepaint(_ChatHistoryLoadingRingPainter oldDelegate) {
    return oldDelegate.color != color ||
        oldDelegate.progress != progress ||
        oldDelegate.strokeWidth != strokeWidth;
  }
}

class _TasteCodeConversationStatus extends StatelessWidget {
  const _TasteCodeConversationStatus({
    required this.title,
    this.detail = '',
    this.loading = false,
  });

  final String title;
  final String detail;
  final bool loading;

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;
    return Container(
      color: palette.conversationBackground,
      child: Center(
        child: Padding(
          padding: const EdgeInsets.all(24),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              if (loading) ...[
                _ChatHistoryLoadingCycle(
                  label: title,
                  color: palette.neutralActive,
                ),
                const SizedBox(height: 12),
              ],
              if (!loading)
                Text(
                  title,
                  style: TextStyle(
                    color: detail.trim().isEmpty ? palette.muted : palette.text,
                  ),
                  textAlign: TextAlign.center,
                ),
              if (detail.trim().isNotEmpty) ...[
                const SizedBox(height: 8),
                Text(
                  detail,
                  style: TextStyle(color: palette.muted, fontSize: 12),
                  textAlign: TextAlign.center,
                ),
              ],
            ],
          ),
        ),
      ),
    );
  }
}

ChatMessage? _lastAssistantMessage(List<ChatMessage> messages) {
  for (var index = messages.length - 1; index >= 0; index--) {
    final message = messages[index];
    if (message.role == MessageRole.assistant) {
      return message;
    }
  }
  return null;
}
