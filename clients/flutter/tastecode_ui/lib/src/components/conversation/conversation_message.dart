// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Extracted from conversation.dart to keep conversation UI maintainable.
part of '../../tastecode_ui.dart';

Object _stableAssistantRevealMessageKey(ChatMessage message) {
  // Keep the reveal identity tied to the in-memory message instance timestamp.
  // Backend id/seq fields can arrive after the first streaming paint; switching
  // from a timestamp key to id/seq mid-turn remounts AssistantBlurryReveal and
  // makes the same assistant response reveal a second time.
  return '${message.role.name}-started-${message.startedAt.microsecondsSinceEpoch}';
}

/// Detects vLLM provider-side reasoning that arrived via explicit `<think>` /
/// `</thinking>` tags in the visible text. The pattern is hoisted to a top-level
/// constant so it is compiled once instead of on every `_MessageView` rebuild.
final RegExp _vllmThinkTagRe =
    RegExp(r'<\s*/?\s*think(?:ing)?\b', caseSensitive: false);

/// Per-message derived values that are expensive to compute but only change
/// when the message's structure changes. Cached against [ChatMessage.renderRevision]
/// so the per-token streaming rebuild path (which does not bump renderRevision
/// for compacted live text appends) reuses the previous computation. Entries are
/// held in an [Expando] keyed on the message instance, so they are garbage
/// collected together with the message when it leaves the conversation.
class _MessageViewDerivedCache {
  int renderRevision = -1;
  String copyText = '';
  bool? _vllmReasoningCameFromThinkTag;
  CompletedConversationTurnSegments? completedTurnSegments;

  bool vllmReasoningCameFromThinkTag(
    ChatMessage message,
    List<ConversationElement> effectiveVisibleDisplayElements,
  ) {
    final cached = _vllmReasoningCameFromThinkTag;
    if (cached != null) {
      return cached;
    }
    final value = _vllmThinkTagRe.hasMatch(
      <String>[
        message.text,
        for (final element in effectiveVisibleDisplayElements) element.text,
      ].join('\n'),
    );
    _vllmReasoningCameFromThinkTag = value;
    return value;
  }
}

final Expando<_MessageViewDerivedCache> _messageViewDerivedCache =
    Expando<_MessageViewDerivedCache>();

_MessageViewDerivedCache _derivedCacheFor(ChatMessage message) {
  final existing = _messageViewDerivedCache[message];
  if (existing != null && existing.renderRevision == message.renderRevision) {
    return existing;
  }
  final cache = existing ?? _MessageViewDerivedCache();
  cache.renderRevision = message.renderRevision;
  return cache;
}

@visibleForTesting
class ConversationMessageTestHarness extends StatelessWidget {
  const ConversationMessageTestHarness({
    super.key,
    required this.message,
    this.workspacePath = '',
    this.turnChangeControls,
    this.onShowArtifactInReview,
    this.onShowFileInReview,
    this.deferLatestAssistantRichContent = true,
  });

  final ChatMessage message;
  final String workspacePath;
  final TurnChangeSummaryControls? turnChangeControls;
  final ValueChanged<String>? onShowArtifactInReview;
  final ValueChanged<String>? onShowFileInReview;
  final bool deferLatestAssistantRichContent;

  @override
  Widget build(BuildContext context) {
    return MaterialApp(
      home: Scaffold(
        body: _MessageView(
          message: message,
          messageIndex: 0,
          onAnswerAsk: (_, __) async {},
          onStopTurn: () {},
          workspacePath: workspacePath,
          runtimeBaseUrl: '',
          onShowArtifactInReview: onShowArtifactInReview ?? (_) {},
          onShowFileInReview: onShowFileInReview ?? (_) {},
          onOpenBrowserTarget: (_) {},
          onOpenArtifact: (_, __) async {},
          turnChangeControls: turnChangeControls,
          isLatestAssistant: true,
          deferLatestAssistantRichContent: deferLatestAssistantRichContent,
        ),
      ),
    );
  }
}

@visibleForTesting
const assistantTurnContentTransitionDuration = Duration(milliseconds: 300);

@visibleForTesting
const assistantTurnContentTransitionReverseDuration =
    Duration(milliseconds: 180);

class _AssistantTurnContentTransition extends StatelessWidget {
  const _AssistantTurnContentTransition({
    required this.transitionKey,
    required this.child,
  });

  final Object transitionKey;
  final Widget child;

  @override
  Widget build(BuildContext context) {
    return AnimatedSwitcher(
      duration: assistantTurnContentTransitionDuration,
      reverseDuration: assistantTurnContentTransitionReverseDuration,
      switchInCurve: Curves.easeOutCubic,
      switchOutCurve: Curves.easeInCubic,
      transitionBuilder: (child, animation) {
        final curved = CurvedAnimation(
          parent: animation,
          curve: Curves.easeOutCubic,
          reverseCurve: Curves.easeInCubic,
        );
        return FadeTransition(
          opacity: curved,
          child: SizeTransition(
            sizeFactor: curved,
            axisAlignment: -1,
            child: SlideTransition(
              position: Tween<Offset>(
                begin: const Offset(0, 0.025),
                end: Offset.zero,
              ).animate(curved),
              child: child,
            ),
          ),
        );
      },
      child: KeyedSubtree(
        key: ValueKey(transitionKey),
        child: child,
      ),
    );
  }
}

class _MessageView extends StatelessWidget {
  const _MessageView({
    required this.message,
    required this.messageIndex,
    required this.onAnswerAsk,
    required this.onStopTurn,
    required this.workspacePath,
    required this.runtimeBaseUrl,
    required this.onShowArtifactInReview,
    required this.onShowFileInReview,
    required this.onOpenBrowserTarget,
    required this.onOpenArtifact,
    this.performanceProbe,
    this.turnChangeControls,
    this.isLatestAssistant = false,
    this.deferLatestAssistantRichContent = false,
    this.reduceRevealMotion = false,
    this.completedHistoryFinalResponseOnly = false,
    this.completedHistoryWorkSummaryOnly = false,
    this.showCompletedHistoryThinkingBlocks = true,
    this.suppressCompletedAssistantStatusLine = false,
  });

  final ChatMessage message;
  final int messageIndex;
  final ChatPerformanceProbe? performanceProbe;
  final Future<void> Function(RuntimeAsk ask, String answer) onAnswerAsk;
  final VoidCallback onStopTurn;
  final String workspacePath;
  final String runtimeBaseUrl;
  final ValueChanged<String> onShowArtifactInReview;
  final ValueChanged<String> onShowFileInReview;
  final ValueChanged<String> onOpenBrowserTarget;
  final Future<void> Function(String path, ArtifactOpenAction action)
      onOpenArtifact;
  final TurnChangeSummaryControls? turnChangeControls;
  final bool isLatestAssistant;
  final bool deferLatestAssistantRichContent;
  final bool reduceRevealMotion;
  final bool completedHistoryFinalResponseOnly;
  final bool completedHistoryWorkSummaryOnly;
  final bool showCompletedHistoryThinkingBlocks;
  final bool suppressCompletedAssistantStatusLine;

  @override
  Widget build(BuildContext context) {
    performanceProbe?.recordMessageBuild(
      role: message.role,
      index: messageIndex,
      visible: true,
    );
    final isUser = message.role == MessageRole.user;
    final now = DateTime.now();
    final displayElements = message.displayElements;
    final hasToolActivity = displayElements.any(
      (element) => element.kind == ConversationElementKind.tool,
    );
    final hasLiveToolActivity =
        hasToolActivity || (!message.turnDone && message.tools.isNotEmpty);
    final messageTextIsThinkingPlaceholder =
        !isUser && _isAwaitingFirstContentPlaceholderText(message.text);
    final messageHasRealNonWhitespaceText =
        message.hasNonWhitespaceText && !messageTextIsThinkingPlaceholder;
    TurnToolSummary? turnSummary;
    if (message.turnDone) {
      turnSummary = message.turnSummary;
      if (turnSummary == null && message.tools.isNotEmpty) {
        turnSummary = buildTurnToolSummary(
          message.tools.values.toList(),
          workspacePath: workspacePath,
        );
        message.turnSummary = turnSummary;
      }
    }
    // fromElements runs multiple O(n) passes over the elements; cache it against
    // renderRevision so completed turns don't pay it on every rebuild.
    final derivedCache = _derivedCacheFor(message);
    final completedTurnSegments = message.turnDone
        ? (derivedCache.completedTurnSegments ??=
            CompletedConversationTurnSegments.fromElements(
            displayElements,
            finalText: message.text,
          ))
        : const CompletedConversationTurnSegments(
            finalOutputElements: <ConversationElement>[],
            workTranscriptElements: <ConversationElement>[],
            hasWorkTranscript: false,
          );
    final completedFinalOutputElements =
        completedTurnSegments.finalOutputElements;
    final completedWorkTranscriptElements =
        completedTurnSegments.workTranscriptElements;
    final hasCompletedWorkTranscript = completedTurnSegments.hasWorkTranscript;
    final hasLoadedFinalResponseAfterToolActivity = !isUser &&
        message.turnDone &&
        hasToolActivity &&
        completedFinalOutputElements.isNotEmpty &&
        messageHasRealNonWhitespaceText;
    final hasLoadedToolActivityWithCanonicalFinalText = !isUser &&
        message.turnDone &&
        message.tools.isNotEmpty &&
        messageHasRealNonWhitespaceText;
    final loadedToolRowHasCanonicalFinalOutput =
        hasLoadedFinalResponseAfterToolActivity &&
            _completedOutputMatchesCanonicalFinalText(
              completedFinalOutputElements,
              message.text,
            );
    final clearOldActivityForFinalOutput = !isUser &&
        message.turnDone &&
        hasToolActivity &&
        completedFinalOutputElements.isNotEmpty &&
        (turnSummary?.hasChanges ?? false);
    if (clearOldActivityForFinalOutput) {
      message.collapseInlineText();
    }
    // formatChatMessageCopyText walks the message elements; cache per revision.
    final copyText = isUser
        ? (derivedCache.copyText.isEmpty
            ? derivedCache.copyText = formatChatMessageCopyText(message)
            : derivedCache.copyText)
        : '';
    final assistantHasCopyableText = !isUser && messageHasRealNonWhitespaceText;
    if (isUser) {
      final isInternalWorkflowPromptLeak =
          chatTextIsInternalWorkflowPromptLeak(message.text);
      final userDisplayText = isInternalWorkflowPromptLeak
          ? ''
          : chatEndUserDisplayText(message.text);
      final isAutoByTasteWorkflowPrompt = !isInternalWorkflowPromptLeak &&
          chatTextIsAutoByTasteWorkflowPrompt(message.text);
      final attachedContextChips = attachedContextChipsForMessage(message);
      final visibleAttachments = isInternalWorkflowPromptLeak
          ? const <ChatAttachment>[]
          : message.attachments;
      final userTextImageLinks = visibleAttachments.isEmpty
          ? extractArtifactFileLinks(userDisplayText, workspacePath)
              .where(_artifactLinkIsImage)
              .toList(growable: false)
          : const <ArtifactFileLink>[];
      if (userDisplayText.trim().isEmpty &&
          attachedContextChips.isEmpty &&
          visibleAttachments.isEmpty &&
          userTextImageLinks.isEmpty) {
        return const SizedBox.shrink();
      }
      return _MessageTimestampOnHover(
        message: message,
        alignment: CrossAxisAlignment.end,
        timestampPadding: const EdgeInsets.only(top: 4, right: 4),
        child: Padding(
          padding: const EdgeInsets.symmetric(vertical: 10),
          child: LayoutBuilder(
            builder: (context, constraints) {
              final copyButtonWidth = copyText.trim().isNotEmpty ? 34.0 : 0.0;
              final maxBubbleWidth = math.min(
                640.0,
                math.max(180.0, constraints.maxWidth - copyButtonWidth),
              );
              return Align(
                alignment: Alignment.centerRight,
                child: Row(
                  mainAxisSize: MainAxisSize.min,
                  crossAxisAlignment: CrossAxisAlignment.end,
                  children: [
                    if (copyText.trim().isNotEmpty) ...[
                      _MessageCopyButton(
                        tooltip: 'Copy prompt',
                        onPressed: () => copyChatMessageText(context, message),
                      ),
                      const SizedBox(width: 6),
                    ],
                    ConstrainedBox(
                      constraints: BoxConstraints(maxWidth: maxBubbleWidth),
                      child: Container(
                        padding: const EdgeInsets.symmetric(
                            horizontal: 15, vertical: 10),
                        decoration: BoxDecoration(
                          color: context.tcPalette.userPromptBackground,
                          borderRadius: BorderRadius.circular(14),
                          border: Border.all(
                            color: context.tcPalette.line.withValues(
                              alpha: context.tcPalette.darkPanels ? 0.48 : 0,
                            ),
                          ),
                        ),
                        child: Column(
                          crossAxisAlignment: CrossAxisAlignment.start,
                          mainAxisSize: MainAxisSize.min,
                          children: [
                            if (userDisplayText.trim().isNotEmpty)
                              isAutoByTasteWorkflowPrompt
                                  ? const _AutoByTasteWorkflowPromptChip()
                                  : SelectableText(
                                      userDisplayText,
                                      style: TextStyle(
                                        color:
                                            context.tcPalette.conversationText,
                                        fontWeight: tcConversationFontWeight,
                                        height: 1.35,
                                      ),
                                    ),
                            if (attachedContextChips.isNotEmpty) ...[
                              if (userDisplayText.trim().isNotEmpty)
                                const SizedBox(height: 10),
                              _AttachedContextChipRow(
                                chips: attachedContextChips,
                              ),
                            ],
                            if (visibleAttachments.isNotEmpty) ...[
                              if (userDisplayText.trim().isNotEmpty)
                                const SizedBox(height: 10),
                              _UserMessageAttachmentsPreview(
                                attachments: visibleAttachments,
                                onOpenArtifact: onOpenArtifact,
                              ),
                            ],
                            if (userTextImageLinks.isNotEmpty) ...[
                              if (userDisplayText.trim().isNotEmpty)
                                const SizedBox(height: 10),
                              _ArtifactLinkWrap(
                                links: userTextImageLinks,
                                onShowArtifactInReview: onShowArtifactInReview,
                                onOpenBrowserTarget: onOpenBrowserTarget,
                                onOpenArtifact: onOpenArtifact,
                              ),
                            ],
                          ],
                        ),
                      ),
                    ),
                  ],
                ),
              );
            },
          ),
        ),
      );
    }
    final visibleDisplayElements = completedHistoryWorkSummaryOnly
        ? const <ConversationElement>[]
        : completedHistoryFinalResponseOnly
            ? completedTurnSegments.visibleFinalResponseElements(
                finalText: message.text,
              )
            : !message.usesVLLMConversationDisplay &&
                    (clearOldActivityForFinalOutput ||
                        hasLoadedToolActivityWithCanonicalFinalText ||
                        (hasLoadedFinalResponseAfterToolActivity &&
                            !loadedToolRowHasCanonicalFinalOutput))
                ? completedTurnSegments.visibleFinalResponseElements(
                    finalText: message.text,
                  )
                : displayElements;
    final visibleElementsAreAwaitingFirstContent =
        _turnIsAwaitingFirstContent(visibleDisplayElements);
    final effectiveVisibleDisplayElements =
        !isUser && !message.turnDone && visibleElementsAreAwaitingFirstContent
            ? const <ConversationElement>[]
            : !isUser &&
                    visibleDisplayElements.isEmpty &&
                    messageHasRealNonWhitespaceText &&
                    (message.turnDone || !hasToolActivity) &&
                    !hasLoadedFinalResponseAfterToolActivity
                ? <ConversationElement>[ConversationElement.text(message.text)]
                : visibleDisplayElements;
    final hasVisibleReasoning = effectiveVisibleDisplayElements.any((element) =>
        element.kind == ConversationElementKind.reasoning &&
        element.text.trim().isNotEmpty);
    final showReasoningBlocks = !completedHistoryFinalResponseOnly ||
        showCompletedHistoryThinkingBlocks;
    // This scans message.text plus every element text and compiles a regex;
    // cache it per renderRevision so streaming rebuilds reuse the result.
    final vllmReasoningCameFromThinkTag = message.usesVLLMConversationDisplay &&
        derivedCache.vllmReasoningCameFromThinkTag(
          message,
          effectiveVisibleDisplayElements,
        );
    // vLLM provider-side reasoning may arrive as a private reasoning buffer.
    // Only render vLLM thinking blocks when they were explicitly present in
    // visible <think> tags; otherwise keep provider reasoning redacted.
    final shouldRenderReasoningBlocks = showReasoningBlocks &&
        (message.hasNonWhitespaceReasoning || hasVisibleReasoning) &&
        (!message.usesVLLMConversationDisplay || vllmReasoningCameFromThinkTag);
    final liveReasoningBlockOwnsThinkingStatus = !message.turnDone &&
        isLatestAssistant &&
        shouldRenderReasoningBlocks &&
        hasVisibleReasoning;
    final liveRedactedVllmReasoningOwnsThinkingStatus = !message.turnDone &&
        isLatestAssistant &&
        message.usesVLLMConversationDisplay &&
        message.hasNonWhitespaceReasoning &&
        !shouldRenderReasoningBlocks;
    final shouldShowFinalChangeSummary = !isUser &&
        message.turnDone &&
        (turnSummary?.hasChanges ?? false) &&
        (clearOldActivityForFinalOutput || !hasToolActivity);
    final suppressedFinalSummaryArtifactPathKeys = shouldShowFinalChangeSummary
        ? _turnSummaryArtifactPathKeys(turnSummary, workspacePath)
        : const <String>{};
    final awaitingFirstContentPlaceholderVisible =
        messageTextIsThinkingPlaceholder ||
            visibleDisplayElements.any(
              (element) =>
                  (element.kind == ConversationElementKind.text ||
                      element.kind == ConversationElementKind.steerPrompt) &&
                  _isAwaitingFirstContentPlaceholderText(element.text),
            );
    final renderedElementWidgets = effectiveVisibleDisplayElements.isEmpty
        ? <Widget>[]
        : _buildConversationElementWidgets(
            effectiveVisibleDisplayElements,
            messageRevealKey: _stableAssistantRevealMessageKey(message),
            onAnswerAsk: onAnswerAsk,
            onStopTurn: onStopTurn,
            selectableText: message.turnDone,
            workspacePath: workspacePath,
            runtimeBaseUrl: runtimeBaseUrl,
            onShowArtifactInReview: onShowArtifactInReview,
            onShowFileInReview: onShowFileInReview,
            onOpenBrowserTarget: onOpenBrowserTarget,
            onOpenArtifact: onOpenArtifact,
            isLatestAssistant: isLatestAssistant,
            assistantText: message.text,
            assistantSummaryText: '',
            // Pass null when the separate final-change-summary widget will render,
            // ensuring mutual exclusivity between inline tool-activity rendering
            // and the standalone summary shown below the message.
            turnSummary: shouldShowFinalChangeSummary ? null : turnSummary,
            turnChangeControls: turnChangeControls,
            dedupeRepeatedText: message.usesLMStudioConversationDisplay,
            suppressAssistantText: false,
            renderReasoningBlocks: shouldRenderReasoningBlocks,
            reasoningDuration: message.elapsed(now),
            showAssistantTextInTurnSummary: false,
            allowExpandedToolDetails:
                !message.usesLMStudioConversationDisplay &&
                    !clearOldActivityForFinalOutput,
            deferRichContent: _shouldDeferAssistantRichContent(
              message: message,
              isLatestAssistant: isLatestAssistant,
              deferLatestAssistantRichContent: deferLatestAssistantRichContent,
            ),
            reduceRevealMotion: reduceRevealMotion,
            hideStreamingAssistantText: false,
            hideStreamingReasoningText: false,
            hideReasoningText: false,
            renderReasoningTextAsRaw: message.usesVLLMConversationDisplay ||
                message.renderReasoningTextAsRaw,
            animateBlocks: isLatestAssistant && !message.turnDone,
            suppressedArtifactPathKeys: suppressedFinalSummaryArtifactPathKeys,
          );
    final showCompletedWorkDurationSummary =
        message.turnDone && hasCompletedWorkTranscript;
    final finalChangeSummaryWidget = shouldShowFinalChangeSummary
        ? _TurnActivitySummary(
            display: buildTurnActivitySummaryDisplay(
              tools: const <RuntimeTool>[],
              summary: turnSummary,
              workspacePath: workspacePath,
            ),
            turnChangeControls: turnChangeControls,
            allowExpandedDetails: true,
            revealSummary: isLatestAssistant,
            completedWorkDuration: showCompletedWorkDurationSummary
                ? message.turnElapsed(now)
                : null,
            completedWorkTranscriptElements: showCompletedWorkDurationSummary
                ? completedWorkTranscriptElements
                : const <ConversationElement>[],
            workspacePath: workspacePath,
            runtimeBaseUrl: runtimeBaseUrl,
            onShowArtifactInReview: onShowArtifactInReview,
            onShowFileInReview: onShowFileInReview,
            onOpenBrowserTarget: onOpenBrowserTarget,
            onOpenArtifact: onOpenArtifact,
          )
        : null;
    final loadedToolActivityTools = message.tools.isNotEmpty
        ? message.tools.values.toList()
        : completedWorkTranscriptElements
            .where((element) => element.kind == ConversationElementKind.tool)
            .map((element) => element.tool)
            .whereType<RuntimeTool>()
            .toList();
    final showLoadedToolActivitySummary = !completedHistoryFinalResponseOnly &&
        finalChangeSummaryWidget == null &&
        (hasLoadedToolActivityWithCanonicalFinalText ||
            (completedHistoryWorkSummaryOnly &&
                showCompletedWorkDurationSummary));
    final loadedToolActivitySummaryWidget = showLoadedToolActivitySummary
        ? _TurnActivitySummary(
            display: buildTurnActivitySummaryDisplay(
              tools: loadedToolActivityTools,
              summary: turnSummary,
              workspacePath: workspacePath,
            ),
            turnChangeControls: turnChangeControls,
            allowExpandedDetails: true,
            revealSummary: false,
            completedWorkDuration: showCompletedWorkDurationSummary
                ? message.turnElapsed(now)
                : null,
            completedWorkTranscriptElements: showCompletedWorkDurationSummary
                ? completedWorkTranscriptElements
                : const <ConversationElement>[],
            workspacePath: workspacePath,
            runtimeBaseUrl: runtimeBaseUrl,
            onShowArtifactInReview: onShowArtifactInReview,
            onShowFileInReview: onShowFileInReview,
            onOpenBrowserTarget: onOpenBrowserTarget,
            onOpenArtifact: onOpenArtifact,
          )
        : null;
    final workedForSummaryActive = showCompletedWorkDurationSummary &&
        (finalChangeSummaryWidget != null ||
            loadedToolActivitySummaryWidget != null);
    final suppressStandaloneCompletedFinalStatusLine = message.turnDone &&
        !workedForSummaryActive &&
        finalChangeSummaryWidget == null &&
        loadedToolActivitySummaryWidget == null &&
        renderedElementWidgets.isNotEmpty &&
        message.tools.isEmpty &&
        completedWorkTranscriptElements.isEmpty;
    final showStaleAssistantCompletionStatus = !message.turnDone &&
        !isLatestAssistant &&
        (messageHasRealNonWhitespaceText ||
            message.hasNonWhitespaceReasoning ||
            visibleDisplayElements.any((element) =>
                element.kind == ConversationElementKind.text &&
                element.text.trim().isNotEmpty));
    final showAssistantTurnStatusLine = !suppressCompletedAssistantStatusLine &&
        !suppressStandaloneCompletedFinalStatusLine &&
        !liveReasoningBlockOwnsThinkingStatus &&
        !workedForSummaryActive &&
        (message.turnDone ||
            isLatestAssistant ||
            showStaleAssistantCompletionStatus) &&
        (!_turnIsAwaitingFirstContent(visibleDisplayElements) ||
            message.tools.isNotEmpty ||
            messageHasRealNonWhitespaceText ||
            message.hasNonWhitespaceReasoning ||
            message.turnDone ||
            assistantHasCopyableText);
    final effectiveShowAssistantTurnStatusLine = showAssistantTurnStatusLine;
    final assistantContentPhase = message.turnDone
        ? finalChangeSummaryWidget != null
            ? 'final-response-with-change-summary'
            : loadedToolActivitySummaryWidget != null
                ? 'final-response-with-work-summary'
                : renderedElementWidgets.isNotEmpty
                    ? 'final-response'
                    : 'completed-empty'
        : visibleElementsAreAwaitingFirstContent &&
                renderedElementWidgets.isEmpty
            ? 'awaiting-first-content'
            : hasLiveToolActivity
                ? 'live-activity'
                : 'streaming-response';
    final assistantContentTransitionKey =
        '${_stableAssistantRevealMessageKey(message)}-$assistantContentPhase';
    final assistantContent = Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        if (liveRedactedVllmReasoningOwnsThinkingStatus)
          const _AnimatedGradientThinkingText()
        else if (effectiveShowAssistantTurnStatusLine)
          Row(
            children: [
              Expanded(
                child: _AssistantTurnStatusLine(
                  message: message,
                  now: now,
                  isLatestAssistant: isLatestAssistant,
                  compactWorkSummaryActive: workedForSummaryActive,
                ),
              ),
              if (assistantHasCopyableText) ...[
                _MessageCopyButton(
                  tooltip: 'Copy response',
                  onPressed: () => copyChatMessageText(context, message),
                ),
                const SizedBox(width: 4),
                _MessageSpeakButton(
                  message: message,
                  runtimeBaseUrl: runtimeBaseUrl,
                ),
              ],
            ],
          ),
        if (workedForSummaryActive) ...[
          const SizedBox(height: 12),
          finalChangeSummaryWidget ?? loadedToolActivitySummaryWidget!,
          if (renderedElementWidgets.isNotEmpty) ...[
            const SizedBox(height: 10),
            ...renderedElementWidgets,
          ],
        ] else ...[
          if (loadedToolActivitySummaryWidget != null) ...[
            const SizedBox(height: 12),
            loadedToolActivitySummaryWidget,
          ],
          if (renderedElementWidgets.isNotEmpty) ...[
            SizedBox(
              height: loadedToolActivitySummaryWidget != null ? 10 : 10,
            ),
            ...renderedElementWidgets,
          ] else if (!message.turnDone &&
              visibleElementsAreAwaitingFirstContent &&
              !liveRedactedVllmReasoningOwnsThinkingStatus) ...[
            const SizedBox(height: 12),
            if (awaitingFirstContentPlaceholderVisible)
              const _AssistantThinkingLine()
            else
              const _StreamingCursorLine(),
          ],
          if (finalChangeSummaryWidget != null) ...[
            SizedBox(
              height: renderedElementWidgets.isNotEmpty ? 10 : 12,
            ),
            finalChangeSummaryWidget,
          ],
        ],
        if (!message.turnDone &&
            renderedElementWidgets.isNotEmpty &&
            !visibleElementsAreAwaitingFirstContent &&
            !liveReasoningBlockOwnsThinkingStatus &&
            !hasLiveToolActivity &&
            shouldRenderReasoningBlocks &&
            hasVisibleReasoning) ...[
          const SizedBox(height: 8),
          const _StreamingCursorLine(),
        ],
      ],
    );
    final messageBody = Container(
      width: double.infinity,
      padding: const EdgeInsets.symmetric(vertical: 16, horizontal: 15),
      child: _AssistantTurnContentTransition(
        transitionKey: assistantContentTransitionKey,
        child: assistantContent,
      ),
    );
    return _MessageTimestampOnHover(
      message: message,
      alignment: CrossAxisAlignment.start,
      timestampPadding: const EdgeInsets.only(top: 6),
      child: RepaintBoundary(
        child: message.turnDone
            ? AnimatedSize(
                duration: const Duration(milliseconds: 220),
                curve: Curves.easeOutCubic,
                alignment: Alignment.topCenter,
                child: messageBody,
              )
            : messageBody,
      ),
    );
  }
}

/// Whether a streaming turn has not yet produced any visible content.
///
/// The animated "Thinking" line stays on screen while this is true: it covers
/// the empty-element case (turn just started) as well as the placeholder case
/// where an element exists but its text is still empty/whitespace.
bool _completedOutputMatchesCanonicalFinalText(
  List<ConversationElement> elements,
  String finalText,
) {
  final outputText = elements
      .where((element) => element.kind == ConversationElementKind.text)
      .map((element) => element.text.trim())
      .where((text) => text.isNotEmpty)
      .join('\n\n')
      .trim();
  final canonical = finalText.trim();
  return outputText.isNotEmpty && canonical == outputText;
}

bool _shouldDeferAssistantRichContent({
  required ChatMessage message,
  required bool isLatestAssistant,
  required bool deferLatestAssistantRichContent,
}) {
  return deferLatestAssistantRichContent &&
      isLatestAssistant &&
      !message.turnDone;
}

bool _isAwaitingFirstContentPlaceholderText(String text) {
  final normalized =
      text.trim().toLowerCase().replaceAll(RegExp(r'[.\u2026]+$'), '').trim();
  return normalized == 'thinking';
}

bool _turnIsAwaitingFirstContent(List<ConversationElement> elements) {
  if (elements.isEmpty) {
    return true;
  }
  for (final element in elements) {
    switch (element.kind) {
      case ConversationElementKind.steerPrompt:
      case ConversationElementKind.text:
        final text = element.text.trim();
        if (text.isNotEmpty && !_isAwaitingFirstContentPlaceholderText(text)) {
          return false;
        }
        break;
      case ConversationElementKind.reasoning:
        if (element.text.trim().isNotEmpty) {
          return false;
        }
        break;
      case ConversationElementKind.tool:
        if (element.tool != null) {
          return false;
        }
        break;
      case ConversationElementKind.ask:
        if (element.ask != null) {
          return false;
        }
        break;
    }
  }
  return true;
}

Set<String> _turnSummaryArtifactPathKeys(
  TurnToolSummary? summary,
  String workspacePath,
) {
  final files = summary?.changedFiles ?? const <DiffFileSummary>[];
  if (files.isEmpty) {
    return const <String>{};
  }
  return files
      .map((file) => ArtifactFileLink.fromPath(file.path, workspacePath))
      .map((link) => normalizeArtifactComparePath(link.reviewPath))
      .where((path) => path.isNotEmpty)
      .toSet();
}

class _AutoByTasteWorkflowPromptChip extends StatelessWidget {
  const _AutoByTasteWorkflowPromptChip();

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;
    return Semantics(
      label: 'AutoByTaste workflow prompt',
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          Container(
            width: 22,
            height: 22,
            decoration: BoxDecoration(
              color: palette.selectedBorder.withValues(alpha: 0.14),
              shape: BoxShape.circle,
              border: Border.all(
                color: palette.selectedBorder.withValues(alpha: 0.38),
              ),
            ),
            child: Icon(
              Icons.bolt_outlined,
              size: 15,
              color: palette.selectedBorder,
            ),
          ),
          const SizedBox(width: 8),
          Text(
            autoByTasteWorkflowDisplayLabel,
            style: TextStyle(
              color: palette.conversationText,
              fontWeight: FontWeight.w700,
              height: 1.35,
            ),
          ),
        ],
      ),
    );
  }
}

class _MessageTimestampOnHover extends StatefulWidget {
  const _MessageTimestampOnHover({
    required this.message,
    required this.child,
    required this.alignment,
    required this.timestampPadding,
  });

  final ChatMessage message;
  final Widget child;
  final CrossAxisAlignment alignment;
  final EdgeInsetsGeometry timestampPadding;

  @override
  State<_MessageTimestampOnHover> createState() =>
      _MessageTimestampOnHoverState();
}

class _MessageTimestampOnHoverState extends State<_MessageTimestampOnHover> {
  bool _hovered = false;

  @override
  Widget build(BuildContext context) {
    final timestamp = formatConversationMessageTimestamp(widget.message);
    return MouseRegion(
      onEnter: (_) => _setHovered(true),
      onExit: (_) => _setHovered(false),
      child: Column(
        crossAxisAlignment: widget.alignment,
        mainAxisSize: MainAxisSize.min,
        children: [
          widget.child,
          Padding(
            padding: widget.timestampPadding,
            child: AnimatedOpacity(
              key: ValueKey(
                'message-timestamp-${widget.message.role.name}-'
                '${widget.message.startedAt.microsecondsSinceEpoch}',
              ),
              opacity: _hovered ? 1 : 0,
              duration: const Duration(milliseconds: 140),
              curve: Curves.easeOutCubic,
              child: Text(
                timestamp,
                style: TextStyle(
                  color: context.tcPalette.muted,
                  fontSize: 11,
                  fontWeight: tcAppFontWeight,
                  height: 1.15,
                ),
              ),
            ),
          ),
        ],
      ),
    );
  }

  void _setHovered(bool value) {
    if (_hovered == value) {
      return;
    }
    setState(() {
      _hovered = value;
    });
  }
}

class _UserMessageAttachmentsPreview extends StatelessWidget {
  const _UserMessageAttachmentsPreview({
    required this.attachments,
    required this.onOpenArtifact,
  });

  final List<ChatAttachment> attachments;
  final Future<void> Function(String path, ArtifactOpenAction action)
      onOpenArtifact;

  @override
  Widget build(BuildContext context) {
    final visible = attachments
        .where((attachment) => attachment.path.trim().isNotEmpty)
        .toList(growable: false);
    if (visible.isEmpty) {
      return const SizedBox.shrink();
    }
    return RepaintBoundary(
      child: Wrap(
        spacing: 8,
        runSpacing: 8,
        children: [
          for (final attachment in visible)
            attachment.isImage
                ? _UserMessageImageAttachmentCard(
                    attachment: attachment,
                    onOpenArtifact: onOpenArtifact,
                  )
                : _UserMessageFileAttachmentChip(
                    attachment: attachment,
                    onOpenArtifact: onOpenArtifact,
                  ),
        ],
      ),
    );
  }
}

/// Result of resolving a user-message image attachment's file path once,
/// kept off the build() path so [io.File.existsSync] doesn't block the UI
/// isolate on every rebuild.
class _AttachmentImageResolve {
  const _AttachmentImageResolve({
    required this.path,
    required this.previewPath,
    required this.displayPath,
    required this.file,
    required this.exists,
    required this.openPath,
    required this.label,
  });

  final String path;
  final String previewPath;
  final String displayPath;
  final io.File? file;
  final bool exists;
  final String openPath;
  final String label;
}

class _UserMessageImageAttachmentCard extends StatefulWidget {
  const _UserMessageImageAttachmentCard({
    required this.attachment,
    required this.onOpenArtifact,
  });

  final ChatAttachment attachment;
  final Future<void> Function(String path, ArtifactOpenAction action)
      onOpenArtifact;

  @override
  State<_UserMessageImageAttachmentCard> createState() =>
      _UserMessageImageAttachmentCardState();
}

class _UserMessageImageAttachmentCardState
    extends State<_UserMessageImageAttachmentCard> {
  // File existence is stable for a given path during this widget's lifetime,
  // so resolve it once up-front instead of calling existsSync() on every
  // build (which blocks the UI isolate).
  late _AttachmentImageResolve _resolved;

  _AttachmentImageResolve _resolveAttachment() {
    final path = widget.attachment.path.trim();
    final previewPath = widget.attachment.previewPath.trim();
    final displayPath = path.isNotEmpty ? path : previewPath;
    final primaryFile = !kIsWeb && path.isNotEmpty ? io.File(path) : null;
    final primaryExists = primaryFile?.existsSync() ?? false;
    final fallbackFile = !kIsWeb &&
            !primaryExists &&
            previewPath.isNotEmpty &&
            previewPath != path
        ? io.File(previewPath)
        : null;
    final fallbackExists = fallbackFile?.existsSync() ?? false;
    final file =
        primaryExists ? primaryFile! : (fallbackExists ? fallbackFile! : null);
    return _AttachmentImageResolve(
      path: path,
      previewPath: previewPath,
      displayPath: displayPath,
      file: file,
      exists: file != null,
      openPath:
          primaryExists ? path : (fallbackExists ? previewPath : displayPath),
      label: widget.attachment.name.trim().isEmpty
          ? displayPath
          : widget.attachment.name.trim(),
    );
  }

  @override
  void initState() {
    super.initState();
    _resolved = _resolveAttachment();
  }

  @override
  void didUpdateWidget(covariant _UserMessageImageAttachmentCard oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (oldWidget.attachment.path != widget.attachment.path ||
        oldWidget.attachment.previewPath != widget.attachment.previewPath ||
        oldWidget.attachment.name != widget.attachment.name) {
      _resolved = _resolveAttachment();
    }
  }

  @override
  Widget build(BuildContext context) {
    final label = _resolved.label;
    final file = _resolved.file;
    final exists = _resolved.exists;
    final openPath = _resolved.openPath;

    return Container(
      width: 190,
      decoration: BoxDecoration(
        color: Colors.transparent,
        borderRadius: BorderRadius.circular(10),
        border:
            Border.all(color: context.tcPalette.line.withValues(alpha: 0.72)),
      ),
      clipBehavior: Clip.antiAlias,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        mainAxisSize: MainAxisSize.min,
        children: [
          InkWell(
            onTap: exists
                ? () =>
                    widget.onOpenArtifact(openPath, ArtifactOpenAction.finder)
                : null,
            child: SizedBox(
              width: double.infinity,
              height: 128,
              child: exists
                  ? Image.file(
                      file!,
                      fit: BoxFit.cover,
                      // Decode at display resolution instead of native. The tile
                      // is 190x128 logical px, so a 2000x1500 screenshot was
                      // previously decoded full-size on the UI isolate.
                      cacheWidth: (190 * MediaQuery.devicePixelRatioOf(context))
                          .round(),
                      cacheHeight:
                          (128 * MediaQuery.devicePixelRatioOf(context))
                              .round(),
                      errorBuilder: (context, error, stackTrace) =>
                          _UserMessageAttachmentFallback(
                        icon: Icons.broken_image_outlined,
                        label: label,
                      ),
                    )
                  : _UserMessageAttachmentFallback(
                      icon: Icons.image_not_supported_outlined,
                      label: label,
                    ),
            ),
          ),
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 7),
            child: Row(
              children: [
                Icon(Icons.image_outlined,
                    size: 14, color: context.tcPalette.text),
                const SizedBox(width: 6),
                Expanded(
                  child: Text(
                    label,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: TextStyle(
                      color: context.tcPalette.muted,
                      fontSize: 11,
                      fontWeight: tcAppFontWeight,
                    ),
                  ),
                ),
              ],
            ),
          ),
        ],
      ),
    );
  }
}

class _UserMessageFileAttachmentChip extends StatelessWidget {
  const _UserMessageFileAttachmentChip({
    required this.attachment,
    required this.onOpenArtifact,
  });

  final ChatAttachment attachment;
  final Future<void> Function(String path, ArtifactOpenAction action)
      onOpenArtifact;

  @override
  Widget build(BuildContext context) {
    final path = attachment.path.trim();
    final label =
        attachment.name.trim().isEmpty ? path : attachment.name.trim();
    return InkWell(
      borderRadius: BorderRadius.circular(999),
      onTap: path.isEmpty
          ? null
          : () => onOpenArtifact(path, ArtifactOpenAction.finder),
      child: Container(
        constraints: const BoxConstraints(maxWidth: 260),
        padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 7),
        decoration: BoxDecoration(
          color: Colors.transparent,
          borderRadius: BorderRadius.circular(999),
          border:
              Border.all(color: context.tcPalette.line.withValues(alpha: 0.72)),
        ),
        child: Row(
          mainAxisSize: MainAxisSize.min,
          children: [
            Icon(Icons.attach_file, size: 14, color: context.tcPalette.text),
            const SizedBox(width: 6),
            Flexible(
              child: Text(
                label,
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
                style: TextStyle(
                  color: context.tcPalette.conversationText,
                  fontSize: 11,
                  fontWeight: tcAppFontWeight,
                ),
              ),
            ),
          ],
        ),
      ),
    );
  }
}

class _UserMessageAttachmentFallback extends StatelessWidget {
  const _UserMessageAttachmentFallback({
    required this.icon,
    required this.label,
  });

  final IconData icon;
  final String label;

  @override
  Widget build(BuildContext context) {
    return Container(
      color: Colors.transparent,
      padding: const EdgeInsets.all(10),
      child: Column(
        mainAxisAlignment: MainAxisAlignment.center,
        children: [
          Icon(icon, color: context.tcPalette.muted, size: 24),
          const SizedBox(height: 6),
          Text(
            label,
            maxLines: 2,
            overflow: TextOverflow.ellipsis,
            textAlign: TextAlign.center,
            style: TextStyle(
              color: context.tcPalette.muted,
              fontSize: 10,
              fontWeight: tcAppFontWeight,
            ),
          ),
        ],
      ),
    );
  }
}

class _AttachedContextChipRow extends StatelessWidget {
  const _AttachedContextChipRow({required this.chips});

  final List<AttachedContextChip> chips;

  @override
  Widget build(BuildContext context) {
    return Wrap(
      spacing: 6,
      runSpacing: 6,
      children: [
        for (final chip in chips) _AttachedContextChipView(chip: chip),
      ],
    );
  }
}

class _AttachedContextChipView extends StatelessWidget {
  const _AttachedContextChipView({required this.chip});

  final AttachedContextChip chip;

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 4),
      decoration: BoxDecoration(
        color: palette.surface.withValues(
          alpha: palette.darkPanels ? 0.30 : 0.58,
        ),
        borderRadius: BorderRadius.circular(999),
        border: Border.all(
          color: palette.line.withValues(alpha: 0.55),
        ),
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          Icon(
            _attachedContextChipIcon(chip.kind),
            size: 13,
            color: palette.muted,
          ),
          const SizedBox(width: 4),
          Text(
            chip.label,
            style: TextStyle(
              color: palette.muted,
              fontSize: 11.5,
              fontWeight: FontWeight.w700,
              letterSpacing: 0.15,
              height: 1.1,
            ),
          ),
        ],
      ),
    );
  }
}

IconData _attachedContextChipIcon(AttachedContextChipKind kind) {
  return switch (kind) {
    AttachedContextChipKind.autoByTaste => Icons.auto_awesome_outlined,
    AttachedContextChipKind.mcp => Icons.extension_outlined,
    AttachedContextChipKind.workflow => Icons.account_tree_outlined,
    AttachedContextChipKind.generic => Icons.info_outline,
  };
}

class _MessageCopyButton extends StatelessWidget {
  const _MessageCopyButton({
    required this.tooltip,
    required this.onPressed,
  });

  final String tooltip;
  final VoidCallback onPressed;

  @override
  Widget build(BuildContext context) {
    return Tooltip(
      message: tooltip,
      child: InkWell(
        borderRadius: BorderRadius.circular(9),
        onTap: onPressed,
        child: Container(
          width: 22,
          height: 22,
          alignment: Alignment.center,
          decoration: BoxDecoration(
            color: Colors.transparent,
            borderRadius: BorderRadius.circular(9),
          ),
          child: Icon(
            Icons.content_copy,
            size: 11,
            color: context.tcPalette.muted,
          ),
        ),
      ),
    );
  }
}

class _MessageSpeakButton extends StatefulWidget {
  const _MessageSpeakButton({
    required this.message,
    required this.runtimeBaseUrl,
  });

  final ChatMessage message;
  final String runtimeBaseUrl;

  @override
  State<_MessageSpeakButton> createState() => _MessageSpeakButtonState();
}

class _MessageSpeakButtonState extends State<_MessageSpeakButton>
    with SingleTickerProviderStateMixin {
  final AudioPlayer _audioPlayer = AudioPlayer();
  StreamSubscription<void>? _audioPlayerCompleteSubscription;
  bool _isPlaying = false;
  bool _isLoading = false;

  @override
  void initState() {
    super.initState();
    _audioPlayerCompleteSubscription =
        _audioPlayer.onPlayerComplete.listen((_) {
      if (mounted) {
        setState(() => _isPlaying = false);
      }
    });
  }

  @override
  void dispose() {
    unawaited(_audioPlayerCompleteSubscription?.cancel());
    unawaited(_audioPlayer.dispose());
    super.dispose();
  }

  Uri _speakUri() {
    final baseUrl = widget.runtimeBaseUrl.trim();
    if (baseUrl.isEmpty) {
      return Uri.parse('/api/inference/audio/speak');
    }
    final base = Uri.parse(baseUrl);
    return base.replace(path: '/api/inference/audio/speak', query: '');
  }

  Future<void> _stopSpeaking() async {
    await _audioPlayer.stop();
    if (mounted) {
      setState(() => _isPlaying = false);
    }
  }

  Future<void> _speak() async {
    if (_isPlaying || _isLoading) return;

    final text = formatChatMessageCopyText(widget.message).trim();
    if (text.isEmpty) return;

    setState(() => _isLoading = true);

    try {
      final response = await http.post(
        _speakUri(),
        headers: {'Content-Type': 'application/json'},
        body: jsonEncode({'text': text}),
      );

      if (!mounted) return;

      if (response.statusCode == 200 && response.bodyBytes.isNotEmpty) {
        await _audioPlayer.stop();
        await playSynthesizedWavBytes(_audioPlayer, response.bodyBytes);
        setState(() => _isPlaying = true);
      } else if (response.statusCode == 404 ||
          response.statusCode == 502 ||
          response.statusCode == 503) {
        if (mounted) {
          showTasteCodeToast(context, 'Audio inference is not available',
              error: true);
        }
      } else {
        if (mounted) {
          showTasteCodeToast(context, 'Speech synthesis failed', error: true);
        }
      }
    } catch (_) {
      if (mounted) {
        showTasteCodeToast(context, 'Failed to synthesize speech', error: true);
      }
    } finally {
      if (mounted) {
        setState(() => _isLoading = false);
      }
    }
  }

  Widget _buttonIcon(BuildContext context) {
    if (_isPlaying) {
      return Icon(
        Icons.stop_circle_outlined,
        size: 11,
        color: context.tcPalette.muted,
      );
    }
    if (_isLoading) {
      return SizedBox(
        width: 11,
        height: 11,
        child: CircularProgressIndicator(
          strokeWidth: 1.5,
          valueColor: AlwaysStoppedAnimation<Color>(context.tcPalette.muted),
        ),
      );
    }
    return Icon(
      Icons.volume_up_outlined,
      size: 11,
      color: context.tcPalette.muted,
    );
  }

  @override
  Widget build(BuildContext context) {
    return Tooltip(
      message: _isPlaying
          ? 'Stop speaking'
          : (_isLoading ? 'Synthesizing speech...' : 'Speak response'),
      child: InkWell(
        borderRadius: BorderRadius.circular(9),
        onTap: _isLoading
            ? null
            : () async {
                if (_isPlaying) {
                  await _stopSpeaking();
                } else {
                  await _speak();
                }
              },
        child: Container(
          width: 22,
          height: 22,
          alignment: Alignment.center,
          decoration: BoxDecoration(
            color: Colors.transparent,
            borderRadius: BorderRadius.circular(9),
          ),
          child: _buttonIcon(context),
        ),
      ),
    );
  }
}

class _AssistantTurnStatusLine extends StatelessWidget {
  const _AssistantTurnStatusLine({
    required this.message,
    required this.now,
    required this.isLatestAssistant,
    this.compactWorkSummaryActive = false,
  });

  final ChatMessage message;
  final DateTime now;
  final bool isLatestAssistant;
  final bool compactWorkSummaryActive;

  @override
  Widget build(BuildContext context) {
    final active = isLatestAssistant && !message.turnDone;
    final label = compactWorkSummaryActive
        ? 'Worked'
        : active
            ? assistantTurnStatusLabel(message, now)
            : _completedAssistantTurnStatusLabel(
                message,
                message.completedAt ?? now,
              );
    return AnimatedSwitcher(
      duration: const Duration(milliseconds: 180),
      switchInCurve: Curves.easeOutCubic,
      switchOutCurve: Curves.easeOutCubic,
      layoutBuilder: (currentChild, previousChildren) {
        return Stack(
          alignment: AlignmentDirectional.centerStart,
          children: [
            ...previousChildren,
            if (currentChild != null) currentChild,
          ],
        );
      },
      child: Row(
        key: ValueKey(label),
        mainAxisSize: MainAxisSize.min,
        children: [
          if (active) ...[
            const _WorkingPulse(size: 10, color: tcBlue),
            const SizedBox(width: 6),
          ] else ...[
            Icon(Icons.check_circle_outline,
                size: 11, color: context.tcPalette.muted),
            const SizedBox(width: 5),
          ],
          Flexible(
            child: Text(
              label,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: TextStyle(
                color: context.tcPalette.muted,
                fontSize: 12,
                fontWeight: tcAppFontWeight,
              ),
            ),
          ),
        ],
      ),
    );
  }
}

String _completedAssistantTurnStatusLabel(
    ChatMessage message, DateTime fallbackNow) {
  final completedAt = message.completedAt ?? fallbackNow;
  final elapsed = completedAt.difference(message.startedAt);
  return 'Worked for ${formatTurnDuration(elapsed)}';
}

class _AssistantThinkingLine extends StatelessWidget {
  const _AssistantThinkingLine();

  @override
  Widget build(BuildContext context) {
    return Semantics(
      label: 'Assistant is waiting to respond',
      child: ExcludeSemantics(
        child: _ThreeDotRippleIndicator(
          color: context.tcPalette.muted,
        ),
      ),
    );
  }
}

class _LMStudioAssistantSummaryBlock extends StatelessWidget {
  const _LMStudioAssistantSummaryBlock({required this.text});

  final String text;

  @override
  Widget build(BuildContext context) {
    final summary = text.trim();
    if (summary.isEmpty) {
      return const SizedBox.shrink();
    }
    return Container(
      key: const ValueKey('turn-activity-assistant-summary'),
      constraints: const BoxConstraints(maxWidth: 760),
      padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 8),
      child: Text(
        previewText(summary, max: 220),
        maxLines: 2,
        softWrap: true,
        overflow: TextOverflow.ellipsis,
        style: TextStyle(
          color: context.tcPalette.text,
          fontSize: responsiveToolCallFontSize(context),
          height: 1.35,
          fontWeight: tcAppFontWeight,
        ),
      ),
    );
  }
}

class _LMStudioReasoningBlock extends StatefulWidget {
  const _LMStudioReasoningBlock({
    required this.text,
    required this.streaming,
    this.hideStreamingText = false,
    this.hideText = false,
    this.renderTextAsRaw = false,
    this.duration,
  });

  final String text;
  final bool streaming;
  final bool hideStreamingText;
  final bool hideText;
  final bool renderTextAsRaw;
  final Duration? duration;

  @override
  State<_LMStudioReasoningBlock> createState() =>
      _LMStudioReasoningBlockState();
}

class _LMStudioReasoningBlockState extends State<_LMStudioReasoningBlock> {
  bool _expanded = false;

  // Per-thought timing: each reasoning block tracks its own duration
  // independently. The timer starts when streaming begins and freezes when
  // the thought completes, so we measure a single thought — not the whole
  // turn loop (which includes tool execution and other reasoning blocks).
  Timer? _elapsedTimer;
  DateTime? _streamingStartedAt;
  Duration? _frozenDuration;

  // Ticked once per second while streaming so only the duration label rebuilds
  // instead of the whole reasoning block (which can carry a large reasoning
  // transcript). See [_buildDurationLabel].
  final ValueNotifier<int> _durationTick = ValueNotifier<int>(0);

  @override
  void initState() {
    super.initState();
    // Streaming reasoning is visible while it arrives; completed thoughts
    // start folded and can be expanded by the user.
    _expanded = widget.streaming;
    // Start the per-thought timer when this reasoning block is live.
    if (widget.streaming) {
      _startThoughtTimer();
    }
  }

  /// Begin counting elapsed seconds for the current thought from zero.
  void _startThoughtTimer() {
    _streamingStartedAt = DateTime.now();
    _frozenDuration = null;
    _elapsedTimer?.cancel();
    _elapsedTimer = Timer.periodic(const Duration(seconds: 1), (_) {
      if (_streamingStartedAt != null && mounted) {
        // Bump a scoped notifier so only the duration label rebuilds, not the
        // entire reasoning block (which would re-run its build and child tree
        // every second during a long multi-thought turn).
        _durationTick.value = _durationTick.value + 1;
      }
    });
  }

  /// Freeze the elapsed duration when the thought finishes streaming.
  void _stopThoughtTimer() {
    if (_streamingStartedAt != null) {
      _frozenDuration = DateTime.now().difference(_streamingStartedAt!);
      if (_frozenDuration!.isNegative) {
        _frozenDuration = Duration.zero;
      }
    }
    _elapsedTimer?.cancel();
    _elapsedTimer = null;
    _streamingStartedAt = null;
  }

  @override
  void didUpdateWidget(covariant _LMStudioReasoningBlock oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (oldWidget.streaming && !widget.streaming) {
      // Thought completed — freeze the timer at its final value and keep
      // the thinking block collapsed (auto-compact) so it stays tidy.
      _stopThoughtTimer();
      _expanded = false;
    } else if (!oldWidget.streaming && widget.streaming) {
      // A new thought started streaming — restart from zero.
      _startThoughtTimer();
    }
  }

  /// The duration of *this* thought, not the whole turn.
  /// Falls back to the externally-provided duration (e.g. for messages
  /// restored from chat history that never streamed live).
  Duration get _thoughtDuration {
    if (_frozenDuration != null) {
      return _frozenDuration!;
    }
    if (_streamingStartedAt != null) {
      final d = DateTime.now().difference(_streamingStartedAt!);
      return d.isNegative ? Duration.zero : d;
    }
    return widget.duration ?? Duration.zero;
  }

  @override
  void dispose() {
    _elapsedTimer?.cancel();
    _durationTick.dispose();
    super.dispose();
  }

  /// Builds the per-thought duration label, rebuilding itself once per second
  /// via [_durationTick] rather than rebuilding the whole reasoning block.
  Widget _buildDurationLabel(TextStyle style) {
    return ValueListenableBuilder<int>(
      valueListenable: _durationTick,
      builder: (context, _, __) {
        return Text(
          'Thought ${math.max(0, _thoughtDuration.inMilliseconds)}ms',
          style: style,
        );
      },
    );
  }

  @override
  Widget build(BuildContext context) {
    final text = _normalizeLMStudioReasoningText(widget.text);
    if (text.isEmpty) {
      return const SizedBox.shrink();
    }

    final toolCallFontSize = responsiveToolCallFontSize(context);

    // Muted reasoning accent colors; keep the card background transparent.
    const brandGreen = Color(0xFF07C05F);
    final isDark = Theme.of(context).brightness == Brightness.dark;
    final accentGreen = isDark
        ? brandGreen.withValues(alpha: 0.55)
        : const Color(0xFF064E3B).withValues(alpha: 0.45);
    const cardBgColor = Colors.transparent;
    const darkCardBgColor = Colors.transparent;
    final showReasoningText = !widget.hideText && _expanded;

    return Container(
      key: const ValueKey('reasoning-block'),
      constraints: const BoxConstraints(maxWidth: 760),
      margin: const EdgeInsets.symmetric(vertical: 4),
      decoration: BoxDecoration(
        color: isDark ? darkCardBgColor : cardBgColor,
        borderRadius: BorderRadius.circular(8),
        border: null,
        boxShadow: const [],
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          // Header - clickable to toggle expand/collapse
          InkWell(
            borderRadius: BorderRadius.circular(8),
            onTap: widget.hideText
                ? null
                : () {
                    setState(() {
                      _expanded = !_expanded;
                    });
                  },
            child: Padding(
              padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 6),
              child: Row(
                children: [
                  // Status indicator area
                  if (widget.streaming) ...[
                    const _AnimatedGradientThinkingText(),
                  ] else ...[
                    // Completed state - lightbulb icon + "Deep Thought Completed"
                    Icon(
                      Icons.lightbulb,
                      size: 16,
                      color: accentGreen,
                    ),
                    const SizedBox(width: 8),
                    _buildDurationLabel(
                      TextStyle(
                        fontSize: 12,
                        color:
                            isDark ? Colors.white54 : const Color(0xFF6B7280),
                        fontWeight: FontWeight.w500,
                      ),
                    ),
                  ],
                  const Spacer(),
                  // Toggle chevron (only show when not streaming)
                  if (!widget.streaming && !widget.hideText) ...[
                    const SizedBox(width: 6),
                    Icon(
                      _expanded
                          ? Icons.keyboard_arrow_up_rounded
                          : Icons.keyboard_arrow_down_rounded,
                      size: 14,
                      color: accentGreen,
                    ),
                  ],
                ],
              ),
            ),
          ),
          // Expandable content area
          AnimatedSize(
            duration: const Duration(milliseconds: 250),
            curve: Curves.easeOutCubic,
            alignment: Alignment.topCenter,
            child: showReasoningText
                ? Container(
                    constraints: const BoxConstraints(maxHeight: 200),
                    decoration: BoxDecoration(
                      border: Border(
                        top: BorderSide(
                          color: isDark
                              ? const Color(0xFF3A3F47)
                              : const Color(0xFFE5E7EB),
                        ),
                      ),
                    ),
                    child: SingleChildScrollView(
                      physics: const ClampingScrollPhysics(),
                      padding: const EdgeInsets.fromLTRB(14, 8, 14, 8),
                      child: widget.renderTextAsRaw
                          ? SelectableText(
                              text,
                              style: TextStyle(
                                fontSize: toolCallFontSize,
                                height: 1.6,
                                color: isDark
                                    ? Colors.white70
                                    : const Color(0xFF6B7280),
                              ),
                            )
                          : _ReasoningMarkdownBlock(
                              text: text,
                              baseStyle: TextStyle(
                                fontSize: toolCallFontSize,
                                height: 1.6,
                                color: isDark
                                    ? Colors.white70
                                    : const Color(0xFF6B7280),
                              ),
                            ),
                    ),
                  )
                : const SizedBox.shrink(),
          ),
        ],
      ),
    );
  }
}

class _ReasoningMarkdownBlock extends StatelessWidget {
  const _ReasoningMarkdownBlock({
    required this.text,
    required this.baseStyle,
  });

  final String text;
  final TextStyle baseStyle;

  @override
  Widget build(BuildContext context) {
    return _AssistantMarkdownContent(
      text: text,
      selectable: true,
      baseStyle: baseStyle,
      workspacePath: '',
      syntaxHighlighter: _TasteCodeMarkdownSyntaxHighlighter(context.tcPalette),
      onShowArtifactInReview: (_) {},
      onOpenBrowserTarget: (_) {},
      onOpenArtifact: (_, __) async {},
    );
  }
}

class _LMStudioReasoningShimmerText extends StatefulWidget {
  const _LMStudioReasoningShimmerText({
    required this.text,
    required this.style,
  });

  final String text;
  final TextStyle style;

  @override
  State<_LMStudioReasoningShimmerText> createState() =>
      _LMStudioReasoningShimmerTextState();
}

class _LMStudioReasoningShimmerTextState
    extends State<_LMStudioReasoningShimmerText>
    with SingleTickerProviderStateMixin {
  late final AnimationController _controller;

  @override
  void initState() {
    super.initState();
    _controller = AnimationController(
      vsync: this,
      duration: const Duration(milliseconds: 2200),
    )..repeat();
  }

  @override
  void dispose() {
    _controller.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    return AnimatedBuilder(
      animation: _controller,
      child: Text(widget.text, style: widget.style),
      builder: (context, child) {
        return ShaderMask(
          blendMode: BlendMode.srcIn,
          shaderCallback: (bounds) {
            final width = math.max(bounds.width, 1.0);
            final shimmerWidth = width * 2;
            final left = -shimmerWidth + (shimmerWidth * 2 * _controller.value);
            return const LinearGradient(
              begin: Alignment.centerLeft,
              end: Alignment.centerRight,
              colors: [
                Color(0xffaeb9c2),
                Color(0xffaeb9c2),
                Color(0xffd7dde4),
                Color(0xfff2f4f8),
                Color(0xffd7dde4),
                Color(0xffaeb9c2),
                Color(0xffaeb9c2),
              ],
              stops: [0.0, 0.32, 0.44, 0.5, 0.56, 0.68, 1.0],
            ).createShader(
              Rect.fromLTWH(left, 0, shimmerWidth, bounds.height),
            );
          },
          child: child,
        );
      },
    );
  }
}

String _normalizeLMStudioReasoningText(String value) {
  return value
      .replaceAll('\r\n', '\n')
      .replaceAll('\r', '\n')
      .replaceAll(RegExp(r'[\u0000-\u0008\u000B\u000C\u000E-\u001F\u007F]'), '')
      .replaceAll(RegExp(r'[\u200B\u200C\u200D\uFEFF]'), '')
      .replaceAll(RegExp(r'[^\S\n]+'), ' ')
      .replaceAll(RegExp(r' *\n *'), '\n')
      .replaceAll(RegExp(r'\n{3,}'), '\n\n')
      .trim();
}

class _StreamingCursorLine extends StatelessWidget {
  const _StreamingCursorLine();

  @override
  Widget build(BuildContext context) {
    return const _AnimatedGradientThinkingText();
  }
}

/// A compact "worker" card for showing a completed assistant turn in chat history.
///
/// This widget renders a single assistant message with:
/// - A collapsible thinking block (hidden by default, expandable)
/// - The assistant's final text output (main content)
/// - Tool call chips rendered as compact worker badges
/// - File change summary if available
///
/// Unlike the full [_MessageView], this card is designed for scrolled-through
/// history where each assistant turn is a single compact card. Users tap any
/// part of the card to expand it into the full detailed view.
class _CompactWorkerCard extends StatefulWidget {
  const _CompactWorkerCard({
    required this.message,
    required this.messageIndex,
    required this.onAnswerAsk,
    required this.onStopTurn,
    required this.workspacePath,
    required this.runtimeBaseUrl,
    required this.onShowArtifactInReview,
    required this.onOpenBrowserTarget,
    required this.onOpenArtifact,
  });

  final ChatMessage message;
  final int messageIndex;
  final Future<void> Function(RuntimeAsk ask, String answer) onAnswerAsk;
  final VoidCallback onStopTurn;
  final String workspacePath;
  final String runtimeBaseUrl;
  final ValueChanged<String> onShowArtifactInReview;
  final ValueChanged<String> onOpenBrowserTarget;
  final Future<void> Function(String path, ArtifactOpenAction action)
      onOpenArtifact;

  @override
  State<_CompactWorkerCard> createState() => _CompactWorkerCardState();
}

class _CompactWorkerCardState extends State<_CompactWorkerCard> {
  bool _expandedReasoning = false;

  TurnToolSummary? _getTurnSummary() {
    var summary = widget.message.turnSummary;
    if (summary == null && widget.message.tools.isNotEmpty) {
      summary = buildTurnToolSummary(
        widget.message.tools.values.toList(),
        workspacePath: widget.workspacePath,
      );
      widget.message.turnSummary = summary;
    }
    return summary;
  }

  @override
  Widget build(BuildContext context) {
    final displayElements = widget.message.displayElements;
    final reasoningElements = displayElements
        .where((e) =>
            e.kind == ConversationElementKind.reasoning &&
            e.text.trim().isNotEmpty)
        .toList();
    final toolElements = displayElements
        .where((e) => e.kind == ConversationElementKind.tool && e.tool != null)
        .toList();
    final textElements = displayElements
        .where((e) =>
            e.kind == ConversationElementKind.text && e.text.trim().isNotEmpty)
        .toList();
    final hasReasoning = reasoningElements.isNotEmpty;
    final hasToolActivity = toolElements.isNotEmpty;
    final turnSummary = _getTurnSummary();
    final hasChangeSummary = turnSummary?.hasChanges ?? false;

    return _MessageTimestampOnHover(
      message: widget.message,
      alignment: CrossAxisAlignment.start,
      timestampPadding: const EdgeInsets.only(top: 6),
      child: InkWell(
        borderRadius: BorderRadius.circular(10),
        onTap: () => setState(() => _expandedReasoning = !_expandedReasoning),
        child: Padding(
          padding: const EdgeInsets.symmetric(vertical: 12, horizontal: 2),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            mainAxisSize: MainAxisSize.min,
            children: [
              // Header row with status
              Row(
                children: [
                  Icon(
                    widget.message.turnDone
                        ? Icons.check_circle_outline
                        : Icons.task_alt_rounded,
                    size: 13,
                    color: context.tcPalette.muted,
                  ),
                  const SizedBox(width: 6),
                  Flexible(
                    child: Text(
                      widget.message.turnDone ? 'Worker' : 'Working',
                      style: TextStyle(
                        color: context.tcPalette.muted,
                        fontSize: 12,
                        fontWeight: tcAppFontWeight,
                      ),
                      overflow: TextOverflow.ellipsis,
                    ),
                  ),
                  if (widget.message.turnDone) ...[
                    const SizedBox(width: 6),
                    Text(
                      widget.message.elapsed().toString().split('.').first,
                      style: TextStyle(
                        color: context.tcPalette.muted.withValues(alpha: 0.6),
                        fontSize: 10,
                        fontWeight: tcAppFontWeight,
                      ),
                    ),
                  ],
                ],
              ),

              // Thinking block (collapsible)
              if (hasReasoning && widget.message.turnDone) ...[
                const SizedBox(height: 6),
                _CompactThinkingBlock(
                  elements: reasoningElements,
                  duration: widget.message.elapsed(),
                  expanded: _expandedReasoning,
                  onToggle: () =>
                      setState(() => _expandedReasoning = !_expandedReasoning),
                ),
              ],

              // Assistant text output
              if (textElements.isNotEmpty ||
                  widget.message.hasNonWhitespaceText) ...[
                if (hasReasoning && widget.message.turnDone)
                  const SizedBox(height: 6),
                _CompactAssistantTextBlock(
                  text: textElements.isNotEmpty
                      ? textElements.map((e) => e.text).join('\n\n')
                      : widget.message.text,
                  selectable: false,
                ),
              ],

              // Tool call chips as compact worker badges
              if (hasToolActivity) ...[
                const SizedBox(height: 6),
                Wrap(
                  spacing: 4,
                  runSpacing: 4,
                  children: toolElements.map((element) {
                    final tool = element.tool!;
                    return _CompactToolChip(tool: tool);
                  }).toList(),
                ),
              ],

              // Change summary badge
              if (hasChangeSummary) ...[
                const SizedBox(height: 6),
                _CompactChangeSummaryBadge(
                  summary: turnSummary!,
                  workspacePath: widget.workspacePath,
                  runtimeBaseUrl: widget.runtimeBaseUrl,
                  onShowArtifactInReview: widget.onShowArtifactInReview,
                  onOpenBrowserTarget: widget.onOpenBrowserTarget,
                  onOpenArtifact: widget.onOpenArtifact,
                ),
              ],

              // Final text summary (if available and separate from inline text)
              if (widget.message.turnDone &&
                  widget.message.copyText.trim().isNotEmpty &&
                  (textElements.isEmpty &&
                      widget.message.text.trim().isEmpty)) ...[
                const SizedBox(height: 6),
                _CompactAssistantTextBlock(
                  text: widget.message.copyText,
                  selectable: false,
                ),
              ],
            ],
          ),
        ),
      ),
    );
  }
}

/// A compact collapsible thinking block for the worker card.
class _CompactThinkingBlock extends StatelessWidget {
  const _CompactThinkingBlock({
    required this.elements,
    required this.duration,
    required this.expanded,
    required this.onToggle,
  });

  final List<ConversationElement> elements;
  final Duration duration;
  final bool expanded;
  final VoidCallback onToggle;

  @override
  Widget build(BuildContext context) {
    final allReasoning = elements.map((e) => e.text).join('\n\n');
    final trimmed = _normalizeLMStudioReasoningText(allReasoning);
    if (trimmed.isEmpty) return const SizedBox.shrink();

    final previewText =
        trimmed.length > 200 ? '${trimmed.substring(0, 200)}…' : trimmed;

    final isDark = Theme.of(context).brightness == Brightness.dark;
    const accentGreen = Color(0xFF07C05F);
    final accent = isDark
        ? accentGreen.withValues(alpha: 0.55)
        : const Color(0xFF064E3B).withValues(alpha: 0.45);

    return InkWell(
      borderRadius: BorderRadius.circular(6),
      onTap: onToggle,
      child: Container(
        constraints: BoxConstraints(
          maxHeight: expanded ? 300.0 : 40.0,
        ),
        decoration: BoxDecoration(
          color: isDark
              ? const Color(0xFF1E2328).withValues(alpha: 0.6)
              : const Color(0xFFF9F9F9),
          borderRadius: BorderRadius.circular(6),
          border: Border.all(
            color: isDark
                ? const Color(0xFF3A3F47).withAlpha(128)
                : const Color(0xFFE5E7EB).withAlpha(128),
            width: 0.5,
          ),
        ),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Padding(
              padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 4),
              child: Row(
                children: [
                  Icon(
                    Icons.lightbulb_outline,
                    size: 12,
                    color: accent,
                  ),
                  const SizedBox(width: 4),
                  Text(
                    '${_formatDuration(duration)} thought · ${elements.length} block${elements.length > 1 ? 's' : ''}',
                    style: TextStyle(
                      fontSize: 10,
                      color: isDark ? Colors.white70 : const Color(0xFF6B7280),
                      fontWeight: FontWeight.w500,
                    ),
                  ),
                  const Spacer(),
                  Icon(
                    expanded
                        ? Icons.keyboard_arrow_up_rounded
                        : Icons.keyboard_arrow_down_rounded,
                    size: 12,
                    color: accent,
                  ),
                ],
              ),
            ),
            if (!expanded) ...[
              Padding(
                padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 2),
                child: Text(
                  previewText,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(
                    fontSize: 10,
                    color: isDark ? Colors.white60 : const Color(0xFF6B7280),
                    height: 1.35,
                  ),
                ),
              ),
            ],
            if (expanded) ...[
              Container(
                constraints: const BoxConstraints(maxHeight: 250),
                decoration: BoxDecoration(
                  border: Border(
                    top: BorderSide(
                      color: isDark
                          ? const Color(0xFF3A3F47)
                          : const Color(0xFFE5E7EB),
                    ),
                  ),
                ),
                child: SingleChildScrollView(
                  physics: const ClampingScrollPhysics(),
                  padding: const EdgeInsets.fromLTRB(8, 4, 8, 4),
                  child: SelectableText(
                    trimmed,
                    style: TextStyle(
                      fontSize: 10,
                      height: 1.5,
                      color: isDark ? Colors.white70 : const Color(0xFF6B7280),
                    ),
                  ),
                ),
              ),
            ],
          ],
        ),
      ),
    );
  }

  String _formatDuration(Duration duration) {
    if (duration.inMilliseconds < 1000) {
      return '${duration.inMilliseconds}ms';
    }
    final seconds = duration.inSeconds;
    if (seconds < 60) return '${seconds}s';
    final minutes = seconds ~/ 60;
    final remainingSeconds = seconds % 60;
    if (remainingSeconds == 0) return '${minutes}m';
    return '${minutes}m ${remainingSeconds}s';
  }
}

/// A compact tool call chip rendered as a worker badge.
class _CompactToolChip extends StatelessWidget {
  const _CompactToolChip({required this.tool});

  final RuntimeTool tool;

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;
    final isError =
        tool.isError || tool.output.trim().isNotEmpty && !tool.running;
    final isRunning = tool.running;
    final chipColor = isError
        ? Colors.red
        : isRunning
            ? palette.neutralActive
            : const Color(0xFF0066CC);

    return Material(
      color: chipColor.withValues(alpha: 0.1),
      borderRadius: BorderRadius.circular(12),
      child: InkWell(
        borderRadius: BorderRadius.circular(12),
        onTap: () {},
        child: Padding(
          padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 3),
          child: Row(
            mainAxisSize: MainAxisSize.min,
            children: [
              Icon(
                isRunning
                    ? Icons.hourglass_empty
                    : (isError ? Icons.error : Icons.play_arrow),
                size: 10,
                color: chipColor,
              ),
              const SizedBox(width: 3),
              Text(
                tool.name,
                style: TextStyle(
                  fontSize: 10,
                  fontWeight: tcAppFontWeight,
                  color: chipColor,
                ),
              ),
              if (tool.input.isNotEmpty) ...[
                const SizedBox(width: 3),
                Text(
                  _compactToolInput(tool.input),
                  style: TextStyle(
                    fontSize: 9,
                    color: chipColor.withValues(alpha: 0.7),
                  ),
                ),
              ],
            ],
          ),
        ),
      ),
    );
  }

  String _compactToolInput(String input) {
    if (input.length <= 30) return input;
    return '${input.substring(0, 30)}…';
  }
}

/// A compact badge for file change summaries.
class _CompactChangeSummaryBadge extends StatelessWidget {
  const _CompactChangeSummaryBadge({
    required this.summary,
    required this.workspacePath,
    required this.runtimeBaseUrl,
    required this.onShowArtifactInReview,
    required this.onOpenBrowserTarget,
    required this.onOpenArtifact,
  });

  final TurnToolSummary summary;
  final String workspacePath;
  final String runtimeBaseUrl;
  final ValueChanged<String> onShowArtifactInReview;
  final ValueChanged<String> onOpenBrowserTarget;
  final Future<void> Function(String path, ArtifactOpenAction action)
      onOpenArtifact;

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;
    final display = buildTurnActivitySummaryDisplay(
      tools: [],
      summary: summary,
      workspacePath: workspacePath,
    );

    if (!display.hasActivity && !summary.hasChanges) {
      return const SizedBox.shrink();
    }

    return InkWell(
      borderRadius: BorderRadius.circular(8),
      onTap: () {},
      child: Container(
        padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 6),
        decoration: BoxDecoration(
          color:
              palette.surface.withValues(alpha: palette.darkPanels ? 0.2 : 0.5),
          borderRadius: BorderRadius.circular(8),
          border: Border.all(
            color:
                palette.line.withValues(alpha: palette.darkPanels ? 0.3 : 0.5),
          ),
        ),
        child: Row(
          mainAxisSize: MainAxisSize.min,
          children: [
            Icon(Icons.edit_outlined, size: 12, color: palette.muted),
            const SizedBox(width: 4),
            Flexible(
              child: Text(
                display.hasActivity
                    ? display.toolCount > 0
                        ? '${summary.changedFiles.length} file(s) changed · ${summary.added > 0 ? '+${summary.added}' : ''}${summary.removed > 0 ? '-${summary.removed}' : ''} lines'
                        : 'Turn complete'
                    : 'Turn complete',
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
                style: TextStyle(
                  fontSize: 11,
                  color: palette.muted,
                  fontWeight: tcAppFontWeight,
                ),
              ),
            ),
          ],
        ),
      ),
    );
  }
}
