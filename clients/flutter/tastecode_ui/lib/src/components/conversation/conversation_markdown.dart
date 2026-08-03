// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Extracted from conversation.dart to keep conversation UI maintainable.
part of '../../tastecode_ui.dart';

List<Widget> _buildConversationElementWidgets(
  List<ConversationElement> elements, {
  required Object messageRevealKey,
  required Future<void> Function(RuntimeAsk ask, String answer) onAnswerAsk,
  required VoidCallback onStopTurn,
  required bool selectableText,
  required String workspacePath,
  required String runtimeBaseUrl,
  required ValueChanged<String> onShowArtifactInReview,
  ValueChanged<String>? onShowFileInReview,
  required ValueChanged<String> onOpenBrowserTarget,
  required Future<void> Function(String path, ArtifactOpenAction action)
      onOpenArtifact,
  required bool isLatestAssistant,
  String assistantText = '',
  String assistantSummaryText = '',
  TurnToolSummary? turnSummary,
  TurnChangeSummaryControls? turnChangeControls,
  bool dedupeRepeatedText = false,
  bool suppressAssistantText = false,
  bool suppressTextBeforeActions = false,
  bool renderReasoningBlocks = false,
  Duration? reasoningDuration,
  bool showAssistantTextInTurnSummary = false,
  bool allowExpandedToolDetails = true,
  bool expandToolActivityDetails = false,
  bool showCollapsedRowWhenExpanded = true,
  bool compactAssistantText = false,
  bool suppressTextInExpandedToolDetails = false,
  bool deferRichContent = false,
  bool reduceRevealMotion = false,
  bool animateBlocks = false,
  bool hideStreamingAssistantText = false,
  bool hideStreamingReasoningText = false,
  bool hideReasoningText = false,
  bool renderReasoningTextAsRaw = false,
  Set<String> suppressedArtifactPathKeys = const <String>{},
}) {
  final widgets = <Widget>[];
  final toolBuffer = <RuntimeTool>[];
  final seenTextBlocks = <String>[];
  final lastToolIndex = _lastConversationToolIndex(elements);
  final lastActionIndex = _lastConversationActionIndex(elements);
  final hasToolActivity = lastToolIndex >= 0;
  final assistantTurnSummaryText = _assistantTurnSummaryPreviewText(
    elements,
    assistantSummaryText: assistantSummaryText,
    assistantText: assistantText,
    suppressAssistantText: suppressAssistantText,
    lastActionIndex: lastActionIndex,
  );
  var toolBufferLastIndex = -1;
  var blockIndex = 0;
  var deferredStreamingPlaceholder = false;
  final pendingStreamingText = StringBuffer();
  var pendingStreamingTextBlockIndex = -1;
  final coalesceLiveAssistantText = isLatestAssistant &&
      !selectableText &&
      !suppressAssistantText &&
      !hideStreamingAssistantText;
  var lastContentBlockKind = '';
  final showFileInReview = onShowFileInReview ?? onShowArtifactInReview;

  void addGap({double height = 12}) {
    if (widgets.isNotEmpty) {
      widgets.add(SizedBox(height: height));
    }
  }

  void addAnimatedBlock(Widget child, String keySuffix) {
    widgets.add(RepaintBoundary(
      child: _ConversationEntrance(
        key: ValueKey('conversation-block-${blockIndex++}-$keySuffix'),
        animate: animateBlocks,
        animateSize: animateBlocks,
        child: child,
      ),
    ));
    lastContentBlockKind = keySuffix;
  }

  void addToolActivity(
    List<RuntimeTool> tools, {
    bool loopActive = false,
    bool showAssistantPreview = false,
  }) {
    if (tools.isEmpty) {
      return;
    }
    final display = buildTurnActivitySummaryDisplay(
      tools: tools,
      summary: toolBufferLastIndex == lastToolIndex ? turnSummary : null,
      workspacePath: workspacePath,
      activeToolLoop: loopActive,
    );
    if (!display.hasActivity) {
      toolBuffer.clear();
      return;
    }
    addGap(
      height: lastContentBlockKind == 'reasoning'
          ? 12
          : lastContentBlockKind == 'text'
              ? 0
              : 12,
    );
    addAnimatedBlock(
      _TurnActivityChips(
        display: display,
        toolLoopActive: loopActive,
        onStopRunningTool: onStopTurn,
        turnChangeControls:
            toolBufferLastIndex == lastToolIndex ? turnChangeControls : null,
        assistantText: assistantText,
        assistantPreviewText:
            showAssistantPreview ? assistantTurnSummaryText : '',
        allowExpandedDetails: allowExpandedToolDetails && !dedupeRepeatedText,
        initiallyExpanded: expandToolActivityDetails,
        showCollapsedRowWhenExpanded: showCollapsedRowWhenExpanded,
        workspacePath: workspacePath,
        runtimeBaseUrl: runtimeBaseUrl,
        onShowArtifactInReview: onShowArtifactInReview,
        onShowFileInReview: showFileInReview,
        onOpenBrowserTarget: onOpenBrowserTarget,
        onOpenArtifact: onOpenArtifact,
      ),
      'tools',
    );
  }

  void addAssistantTextBlock(String text, int sourceBlockIndex) {
    final followsReasoning = lastContentBlockKind == 'reasoning';
    final displayText =
        followsReasoning ? _trimLeadingBlankDisplayLines(text) : text;
    if (displayText.trim().isEmpty) {
      return;
    }
    final suppressStreamingPlaceholder = !selectableText &&
        followsReasoning &&
        assistantVisibleStreamingText(displayText).trim().isEmpty;
    if (suppressStreamingPlaceholder) {
      return;
    }
    addGap(height: followsReasoning ? 0 : 12);
    addAnimatedBlock(
      compactAssistantText
          ? _CompactAssistantTextBlock(
              text: displayText,
              selectable: selectableText,
            )
          : _AssistantTextBlock(
              text: displayText,
              duplicateSourceText:
                  assistantText.trim().isEmpty ? displayText : assistantText,
              revealKey: assistantRevealKey(
                messageRevealKey: messageRevealKey,
                blockIndex: sourceBlockIndex,
              ),
              selectable: selectableText,
              workspacePath: workspacePath,
              onShowArtifactInReview: onShowArtifactInReview,
              onOpenBrowserTarget: onOpenBrowserTarget,
              onOpenArtifact: onOpenArtifact,
              deferRichContent: deferRichContent,
              reduceRevealMotion: reduceRevealMotion,
              showIncompleteStreamingText: coalesceLiveAssistantText,
              suppressedArtifactPathKeys: suppressedArtifactPathKeys,
            ),
      'text',
    );
  }

  void flushPendingStreamingText() {
    if (pendingStreamingText.isEmpty) {
      return;
    }
    final text = pendingStreamingText.toString();
    final followsReasoning = lastContentBlockKind == 'reasoning';
    final suppressStreamingPlaceholder = !selectableText &&
        followsReasoning &&
        assistantVisibleStreamingText(text).trim().isEmpty;
    if (!suppressStreamingPlaceholder) {
      deferredStreamingPlaceholder = false;
    }
    addAssistantTextBlock(
      text,
      pendingStreamingTextBlockIndex < 0
          ? blockIndex
          : pendingStreamingTextBlockIndex,
    );
    pendingStreamingText.clear();
    pendingStreamingTextBlockIndex = -1;
  }

  void flushTools({bool loopActive = false}) {
    if (toolBuffer.isEmpty) {
      return;
    }
    addToolActivity(
      List<RuntimeTool>.unmodifiable(toolBuffer),
      loopActive: loopActive,
      showAssistantPreview: selectableText &&
          showAssistantTextInTurnSummary &&
          toolBufferLastIndex == lastToolIndex,
    );
    toolBuffer.clear();
    toolBufferLastIndex = -1;
  }

  for (var index = 0; index < elements.length; index++) {
    final element = elements[index];
    switch (element.kind) {
      case ConversationElementKind.steerPrompt:
      case ConversationElementKind.text:
        var text = element.text;
        if (text.trim().isEmpty) {
          continue;
        }
        if (suppressTextInExpandedToolDetails &&
            expandToolActivityDetails &&
            !showCollapsedRowWhenExpanded &&
            hasToolActivity) {
          rememberLMStudioRepeatedAssistantText(element.text, seenTextBlocks);
          continue;
        }
        if (suppressAssistantText) {
          rememberLMStudioRepeatedAssistantText(element.text, seenTextBlocks);
          continue;
        }
        if (suppressTextBeforeActions &&
            _hasLaterConversationAction(elements, index)) {
          rememberLMStudioRepeatedAssistantText(element.text, seenTextBlocks);
          continue;
        }
        if (dedupeRepeatedText) {
          text = dedupeLMStudioRepeatedAssistantText(text, seenTextBlocks);
          rememberLMStudioRepeatedAssistantText(element.text, seenTextBlocks);
          if (text.trim().isEmpty) {
            continue;
          }
        }
        if (coalesceLiveAssistantText) {
          final placeholderOnly = !selectableText &&
              assistantVisibleStreamingText(text).trim().isEmpty;
          if (placeholderOnly &&
              lastContentBlockKind == 'reasoning' &&
              renderReasoningBlocks &&
              !hideStreamingReasoningText &&
              !hideReasoningText) {
            deferredStreamingPlaceholder = false;
            continue;
          }
          deferredStreamingPlaceholder = false;
          flushTools();
          if (pendingStreamingText.isEmpty) {
            pendingStreamingTextBlockIndex = blockIndex;
          }
          pendingStreamingText.write(text);
          continue;
        }
        if (hideStreamingAssistantText && !selectableText) {
          deferredStreamingPlaceholder = true;
          continue;
        }
        final placeholderOnly = !selectableText &&
            assistantVisibleStreamingText(text).trim().isEmpty;
        if (placeholderOnly &&
            _hasLaterRenderableElement(
              elements,
              index,
              suppressAssistantText: suppressAssistantText,
            )) {
          deferredStreamingPlaceholder = !_hasLaterRenderableReasoning(
            elements,
            index,
            renderReasoningBlocks: renderReasoningBlocks,
            hideStreamingReasoningText: hideStreamingReasoningText,
            hideReasoningText: hideReasoningText,
          );
          continue;
        }
        deferredStreamingPlaceholder = false;
        flushTools();
        addAssistantTextBlock(text, blockIndex);
        break;
      case ConversationElementKind.reasoning:
        if (!renderReasoningBlocks) {
          flushTools();
          break;
        }
        final reasoning = _normalizeLMStudioReasoningText(element.text);
        if (reasoning.isEmpty) {
          break;
        }
        if (hideStreamingReasoningText || hideReasoningText) {
          break;
        }
        flushPendingStreamingText();
        // Flush any pending tool group before emitting the reasoning block so
        // it stays below the thinking block that preceded it — mirroring the
        // text/ask branches. Flushing after would push the previous tool group
        // below this (newer) reasoning block.
        flushTools();
        addGap();
        addAnimatedBlock(
          _LMStudioReasoningBlock(
            text: reasoning,
            streaming: !selectableText &&
                !_hasLaterRenderableElement(
                  elements,
                  index,
                  suppressAssistantText: suppressAssistantText,
                ),
            hideStreamingText: hideStreamingReasoningText,
            hideText: hideReasoningText,
            renderTextAsRaw: renderReasoningTextAsRaw,
            duration: element.completedDuration ?? reasoningDuration,
          ),
          'reasoning',
        );
        break;
      case ConversationElementKind.tool:
        flushPendingStreamingText();
        final tool = element.tool;
        if (tool != null) {
          final richResult = resolveRuntimeToolRichResult(tool);
          if (richResult != null &&
              richResult.status != PluginRichMediaStatus.unsupported) {
            flushTools();
            addGap();
            addAnimatedBlock(
              _PluginRichResultCard(result: richResult),
              'rich-tool-${tool.key}',
            );
            break;
          }
          // Consecutive tools always accumulate into a single grouped chip
          // line; only a text/ask/reasoning boundary (or a rich-media card)
          // flushes the current group and starts a new one.
          toolBuffer.add(tool);
          toolBufferLastIndex = index;
        }
        break;
      case ConversationElementKind.ask:
        flushPendingStreamingText();
        flushTools();
        final ask = element.ask;
        if (ask != null) {
          deferredStreamingPlaceholder = false;
          addGap();
          addAnimatedBlock(
            _AskPromptView(
              ask: ask,
              onAnswer: onAnswerAsk,
              showQuickAnswers: isLatestAssistant,
              assistantText: assistantText,
            ),
            'ask-${ask.id}',
          );
        }
        break;
    }
  }
  flushPendingStreamingText();
  flushTools(loopActive: !selectableText);
  if (deferredStreamingPlaceholder && !selectableText) {
    addGap();
    if (lastContentBlockKind != 'reasoning') {
      addAnimatedBlock(
        const _AssistantThinkingLine(),
        'thinking-latest',
      );
    }
  }
  if (selectableText &&
      showAssistantTextInTurnSummary &&
      !hasToolActivity &&
      assistantTurnSummaryText.trim().isNotEmpty) {
    addGap();
    addAnimatedBlock(
      _LMStudioAssistantSummaryBlock(text: assistantTurnSummaryText),
      'assistant-summary',
    );
  }
  return widgets;
}

bool _hasLaterConversationAction(
  List<ConversationElement> elements,
  int index,
) =>
    conversationElementHasActionAfter(elements, index);

bool _hasLaterRenderableElement(
  List<ConversationElement> elements,
  int index, {
  bool suppressAssistantText = false,
}) {
  for (var i = index + 1; i < elements.length; i++) {
    final element = elements[i];
    switch (element.kind) {
      case ConversationElementKind.steerPrompt:
      case ConversationElementKind.text:
        if (!suppressAssistantText && element.text.trim().isNotEmpty) {
          return true;
        }
        break;
      case ConversationElementKind.reasoning:
        if (_normalizeLMStudioReasoningText(element.text).isNotEmpty) {
          return true;
        }
        break;
      case ConversationElementKind.tool:
        if (element.tool != null) {
          return true;
        }
        break;
      case ConversationElementKind.ask:
        if (element.ask != null) {
          return true;
        }
        break;
    }
  }
  return false;
}

bool _hasLaterRenderableReasoning(
  List<ConversationElement> elements,
  int index, {
  required bool renderReasoningBlocks,
  required bool hideStreamingReasoningText,
  required bool hideReasoningText,
}) {
  if (!renderReasoningBlocks ||
      hideStreamingReasoningText ||
      hideReasoningText) {
    return false;
  }
  for (var i = index + 1; i < elements.length; i++) {
    final element = elements[i];
    if (element.kind == ConversationElementKind.reasoning &&
        _normalizeLMStudioReasoningText(element.text).isNotEmpty) {
      return true;
    }
  }
  return false;
}

int _lastConversationToolIndex(List<ConversationElement> elements) {
  for (var index = elements.length - 1; index >= 0; index--) {
    final element = elements[index];
    if (element.kind == ConversationElementKind.tool && element.tool != null) {
      return index;
    }
  }
  return -1;
}

int _lastConversationActionIndex(List<ConversationElement> elements) {
  for (var index = elements.length - 1; index >= 0; index--) {
    final element = elements[index];
    if (element.kind == ConversationElementKind.tool && element.tool != null) {
      return index;
    }
    if (element.kind == ConversationElementKind.ask && element.ask != null) {
      return index;
    }
  }
  return -1;
}

String _assistantTurnSummaryPreviewText(
  List<ConversationElement> elements, {
  required String assistantSummaryText,
  required String assistantText,
  required bool suppressAssistantText,
  required int lastActionIndex,
}) {
  if (suppressAssistantText && lastActionIndex >= 0) {
    return visibleLMStudioAssistantTextBlocks(
      elements.skip(lastActionIndex + 1).toList(growable: false),
    ).join('\n\n');
  }
  if (assistantSummaryText.trim().isNotEmpty) {
    return assistantSummaryText;
  }
  if (suppressAssistantText) {
    return visibleLMStudioAssistantTextBlocks(elements).join('\n\n');
  }
  return assistantText;
}

class _AnimatedGradientThinkingText extends StatefulWidget {
  const _AnimatedGradientThinkingText();

  @override
  State<_AnimatedGradientThinkingText> createState() =>
      _AnimatedGradientThinkingTextState();
}

class _AnimatedGradientThinkingTextState
    extends State<_AnimatedGradientThinkingText>
    with SingleTickerProviderStateMixin {
  late final AnimationController _controller;

  @override
  void initState() {
    super.initState();
    _controller = AnimationController(
      vsync: this,
      duration: const Duration(milliseconds: 2500),
    )..repeat();
  }

  @override
  void dispose() {
    _controller.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    const effectiveStyle = TextStyle(
      color: Colors.white,
      fontWeight: tcConversationFontWeight,
      height: 1.55,
      fontSize: tcAssistantBodyFontSize,
      letterSpacing: 0,
    );
    return AnimatedBuilder(
      animation: _controller,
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
                Color(0xff64748b),
                Color(0xff64748b),
                Color(0xffe2e8f0),
                Colors.white,
                Color(0xffe2e8f0),
                Color(0xff64748b),
                Color(0xff64748b),
              ],
              stops: [0.0, 0.32, 0.44, 0.5, 0.56, 0.68, 1.0],
            ).createShader(
              Rect.fromLTWH(left, 0, shimmerWidth, bounds.height),
            );
          },
          child: child,
        );
      },
      child: const Text('Thinking', style: effectiveStyle),
    );
  }
}

class _CompactAssistantTextBlock extends StatelessWidget {
  const _CompactAssistantTextBlock({
    required this.text,
    required this.selectable,
  });

  final String text;
  final bool selectable;

  @override
  Widget build(BuildContext context) {
    final displayText = text.trim();
    if (displayText.isEmpty) {
      return const SizedBox.shrink();
    }
    final palette = context.tcPalette;
    final style = TextStyle(
      color: palette.conversationText,
      fontSize: responsiveToolCallFontSize(context),
      height: 1.25,
      fontWeight: tcAppFontWeight,
      letterSpacing: 0,
    );
    return RepaintBoundary(
      child: Padding(
        key: const ValueKey('compact-assistant-activity-text'),
        padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 5),
        child: Row(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Padding(
              padding: const EdgeInsets.only(top: 2),
              child: Icon(
                Icons.auto_awesome_rounded,
                size: 12,
                color: palette.muted,
              ),
            ),
            const SizedBox(width: 8),
            Expanded(
              child: selectable
                  ? SelectableText(
                      displayText,
                      style: style,
                    )
                  : Text(
                      displayText,
                      style: style,
                    ),
            ),
          ],
        ),
      ),
    );
  }
}

class _AssistantTextBlock extends StatelessWidget {
  const _AssistantTextBlock({
    required this.text,
    required this.duplicateSourceText,
    required this.revealKey,
    required this.selectable,
    required this.workspacePath,
    required this.onShowArtifactInReview,
    required this.onOpenBrowserTarget,
    required this.onOpenArtifact,
    this.deferRichContent = false,
    this.reduceRevealMotion = false,
    this.showIncompleteStreamingText = false,
    this.suppressedArtifactPathKeys = const <String>{},
  });

  final String text;
  final String duplicateSourceText;
  final Object revealKey;
  final bool selectable;
  final String workspacePath;
  final ValueChanged<String> onShowArtifactInReview;
  final ValueChanged<String> onOpenBrowserTarget;
  final Future<void> Function(String path, ArtifactOpenAction action)
      onOpenArtifact;
  final bool deferRichContent;
  final bool reduceRevealMotion;
  final bool showIncompleteStreamingText;
  final Set<String> suppressedArtifactPathKeys;

  static const _baseStyle = TextStyle(
    fontWeight: tcConversationFontWeight,
    height: 1.55,
    fontSize: tcAssistantBodyFontSize,
  );

  @override
  Widget build(BuildContext context) {
    final style = _baseStyle.copyWith(
      color: context.tcPalette.conversationText,
    );
    final boundaryVisibleText =
        selectable ? text : assistantVisibleStreamingText(text);
    final renderText = deferRichContent
        ? text
        : selectable || showIncompleteStreamingText
            ? text
            : boundaryVisibleText;
    if (renderText.trim().isEmpty) {
      if (!selectable && text.trim().isNotEmpty) {
        return const RepaintBoundary(child: _AnimatedGradientThinkingText());
      }
      return const SizedBox.shrink();
    }
    final extractedArtifactLinks = selectable
        ? extractArtifactFileLinks(renderText, workspacePath)
        : const <ArtifactFileLink>[];
    final artifactLinks = suppressedArtifactPathKeys.isEmpty
        ? extractedArtifactLinks
        : extractedArtifactLinks
            .where((link) => !_artifactLinkMatchesSuppressedSummaryPath(
                link, suppressedArtifactPathKeys))
            .toList(growable: false);
    final markdownArtifactLinks = artifactLinks
        .where((link) => isMarkdownArtifactPath(link.reviewPath))
        .toList(growable: false);
    Widget body;
    final textCanUsePlainText = _assistantTextCanUsePlainText(renderText);
    final shouldDeferRichMarkdown = deferRichContent && textCanUsePlainText;
    final useDeferredStreamingText =
        !selectable && deferRichContent && textCanUsePlainText;
    final useCheapStreamingText = useDeferredStreamingText ||
        (!selectable && showIncompleteStreamingText && textCanUsePlainText);
    if (useCheapStreamingText) {
      body = _SmoothWordRevealText(
        renderText,
        key: const ValueKey('cheap-streaming-assistant-text'),
        revealKey: revealKey,
        style: style,
      );
    } else if (shouldDeferRichMarkdown) {
      body = Text(
        renderText,
        key: const ValueKey('deferred-static-assistant-text'),
        style: style,
      );
    } else if (selectable && _assistantTextCanUsePlainText(renderText)) {
      body = SelectionArea(
        child: Text(
          renderText,
          key: const ValueKey('completed-assistant-plain-text'),
          style: style,
        ),
      );
    } else if (selectable) {
      body = _AssistantMarkdownBlock(
        text: renderText,
        selectable: true,
        baseStyle: style,
        workspacePath: workspacePath,
        onShowArtifactInReview: onShowArtifactInReview,
        onOpenBrowserTarget: onOpenBrowserTarget,
        onOpenArtifact: onOpenArtifact,
      );
    } else {
      body = _StreamingAssistantMarkdownBlock(
        text: renderText,
        baseStyle: style,
        workspacePath: workspacePath,
        onShowArtifactInReview: onShowArtifactInReview,
        onOpenBrowserTarget: onOpenBrowserTarget,
        onOpenArtifact: onOpenArtifact,
        reduceMotion: reduceRevealMotion,
        animateInitial: !deferRichContent,
      );
    }
    final shouldBlurReveal = deferRichContent && useCheapStreamingText;
    final revealedBody = shouldBlurReveal
        ? AssistantBlurryReveal(
            revealKey: revealKey,
            textLength: renderText.length,
            isStreaming: true,
            reduceMotion: reduceRevealMotion,
            child: body,
          )
        : body;
    final reveal = _StreamingAnswerRevealFrame(
      isStreaming: useCheapStreamingText,
      child: revealedBody,
    );
    if (artifactLinks.isEmpty) {
      return RepaintBoundary(child: reveal);
    }
    return RepaintBoundary(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          reveal,
          const SizedBox(height: 8),
          _ArtifactLinkWrap(
            links: artifactLinks,
            onShowArtifactInReview: onShowArtifactInReview,
            onOpenBrowserTarget: onOpenBrowserTarget,
            onOpenArtifact: onOpenArtifact,
          ),
          if (markdownArtifactLinks.isNotEmpty) ...[
            const SizedBox(height: 10),
            for (var index = 0;
                index < markdownArtifactLinks.length;
                index++) ...[
              _InlineMarkdownArtifactPreview(
                link: markdownArtifactLinks[index],
                sourceText: duplicateSourceText,
                workspacePath: workspacePath,
                onShowArtifactInReview: onShowArtifactInReview,
                onOpenArtifact: onOpenArtifact,
              ),
              if (index != markdownArtifactLinks.length - 1)
                const SizedBox(height: 10),
            ],
          ],
        ],
      ),
    );
  }
}

final RegExp _leadingBlankLinesRe = RegExp(r'^(?:[ \t]*\r?\n)+');
final RegExp _markdownSpecialCharRe = RegExp(r'[`*_\[\]#>\-|]');

String _trimLeadingBlankDisplayLines(String text) {
  return text.replaceFirst(_leadingBlankLinesRe, '');
}

bool _assistantTextCanUsePlainText(String text) {
  if (text.contains('\n')) {
    return false;
  }
  return !_markdownSpecialCharRe.hasMatch(text);
}

bool _artifactLinkMatchesSuppressedSummaryPath(
  ArtifactFileLink link,
  Set<String> suppressedPathKeys,
) {
  final reviewPath = normalizeArtifactComparePath(link.reviewPath);
  return suppressedPathKeys.contains(reviewPath) ||
      suppressedPathKeys
          .any((path) => artifactPathMatchesDiff(reviewPath, path));
}

@visibleForTesting
class AssistantStreamingTextTestHarness extends StatelessWidget {
  const AssistantStreamingTextTestHarness({
    super.key,
    required this.text,
    required this.selectable,
    this.deferRichContent = false,
  });

  final String text;
  final bool selectable;
  final bool deferRichContent;

  @override
  Widget build(BuildContext context) {
    return _AssistantTextBlock(
      text: text,
      duplicateSourceText: text,
      revealKey: assistantRevealKey(
        messageRevealKey: 'test-assistant-message',
      ),
      selectable: selectable,
      workspacePath: '',
      onShowArtifactInReview: (_) {},
      onOpenBrowserTarget: (_) {},
      onOpenArtifact: (_, __) async {},
      deferRichContent: deferRichContent,
    );
  }
}

@visibleForTesting
class ConversationElementWidgetsTestHarness extends StatelessWidget {
  const ConversationElementWidgetsTestHarness({
    super.key,
    required this.elements,
    this.assistantText = '',
    this.assistantSummaryText = '',
    this.selectableText = true,
    this.dedupeRepeatedText = false,
    this.suppressAssistantText = false,
    this.suppressTextBeforeActions = false,
    this.renderReasoningBlocks = false,
    this.showAssistantTextInTurnSummary = false,
    this.allowExpandedToolDetails = true,
    this.deferRichContent = false,
    this.hideStreamingAssistantText = false,
    this.workspacePath = '',
    this.onOpenBrowserTarget,
    this.suppressedArtifactPathKeys = const <String>{},
  });

  final List<ConversationElement> elements;
  final String assistantText;
  final String assistantSummaryText;
  final bool selectableText;
  final bool dedupeRepeatedText;
  final bool suppressAssistantText;
  final bool suppressTextBeforeActions;
  final bool renderReasoningBlocks;
  final bool showAssistantTextInTurnSummary;
  final bool allowExpandedToolDetails;
  final bool deferRichContent;
  final bool hideStreamingAssistantText;
  final String workspacePath;
  final ValueChanged<String>? onOpenBrowserTarget;
  final Set<String> suppressedArtifactPathKeys;

  @override
  Widget build(BuildContext context) {
    return MaterialApp(
      home: Scaffold(
        body: SingleChildScrollView(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: _buildConversationElementWidgets(
              elements,
              messageRevealKey: 'conversation-element-test',
              onAnswerAsk: (_, __) async {},
              onStopTurn: () {},
              selectableText: selectableText,
              workspacePath: workspacePath,
              runtimeBaseUrl: '',
              onShowArtifactInReview: (_) {},
              onOpenBrowserTarget: onOpenBrowserTarget ?? (_) {},
              onOpenArtifact: (_, __) async {},
              isLatestAssistant: true,
              assistantText: assistantText,
              assistantSummaryText: assistantSummaryText,
              dedupeRepeatedText: dedupeRepeatedText,
              suppressAssistantText: suppressAssistantText,
              suppressTextBeforeActions: suppressTextBeforeActions,
              renderReasoningBlocks: renderReasoningBlocks,
              showAssistantTextInTurnSummary: showAssistantTextInTurnSummary,
              allowExpandedToolDetails: allowExpandedToolDetails,
              deferRichContent: deferRichContent,
              hideStreamingAssistantText: hideStreamingAssistantText,
              animateBlocks: !selectableText,
              suppressedArtifactPathKeys: suppressedArtifactPathKeys,
            ),
          ),
        ),
      ),
    );
  }
}

Object assistantRevealKey({
  required Object messageRevealKey,
  int blockIndex = 0,
}) {
  return Object.hash(messageRevealKey, blockIndex);
}

const _maxRememberedAssistantRevealKeys = 512;
final _rememberedAssistantRevealKeys = <Object>{};
final _rememberedAssistantRevealKeyOrder = <Object>[];

Object _assistantRevealMemoryKey(String namespace, Object revealKey) {
  return Object.hash(namespace, revealKey);
}

bool _assistantRevealWasRemembered(String namespace, Object revealKey) {
  return _rememberedAssistantRevealKeys.contains(
    _assistantRevealMemoryKey(namespace, revealKey),
  );
}

void _rememberAssistantReveal(String namespace, Object revealKey) {
  final key = _assistantRevealMemoryKey(namespace, revealKey);
  if (!_rememberedAssistantRevealKeys.add(key)) {
    return;
  }
  _rememberedAssistantRevealKeyOrder.add(key);
  while (_rememberedAssistantRevealKeyOrder.length >
      _maxRememberedAssistantRevealKeys) {
    final evicted = _rememberedAssistantRevealKeyOrder.removeAt(0);
    _rememberedAssistantRevealKeys.remove(evicted);
  }
}

@visibleForTesting
void clearAssistantRevealMemoryForTest() {
  _rememberedAssistantRevealKeys.clear();
  _rememberedAssistantRevealKeyOrder.clear();
}

class _InlineMarkdownArtifactPreview extends StatefulWidget {
  const _InlineMarkdownArtifactPreview({
    required this.link,
    required this.sourceText,
    required this.workspacePath,
    required this.onShowArtifactInReview,
    required this.onOpenArtifact,
  });

  final ArtifactFileLink link;
  final String sourceText;
  final String workspacePath;
  final ValueChanged<String> onShowArtifactInReview;
  final Future<void> Function(String path, ArtifactOpenAction action)
      onOpenArtifact;

  @override
  State<_InlineMarkdownArtifactPreview> createState() =>
      _InlineMarkdownArtifactPreviewState();
}

class _InlineMarkdownArtifactPreviewState
    extends State<_InlineMarkdownArtifactPreview> {
  Future<String>? _content;
  var _expanded = false;

  @override
  void didUpdateWidget(covariant _InlineMarkdownArtifactPreview oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (oldWidget.link.absolutePath != widget.link.absolutePath) {
      _content = null;
      _expanded = false;
    }
  }

  void _toggleExpanded() {
    setState(() {
      _expanded = !_expanded;
      if (_expanded) {
        _content ??= _readContent();
      }
    });
  }

  Future<String> _readContent() => Future<String>.microtask(_readContentSync);

  String _readContentSync() {
    if (kIsWeb) {
      throw UnsupportedError(
          'Markdown file previews are not available on web.');
    }
    final absolutePath = artifactAbsolutePath(
      widget.link.absolutePath,
      widget.workspacePath,
    );
    if (absolutePath.trim().isEmpty) {
      return '';
    }
    final file = io.File(absolutePath);
    if (!file.existsSync()) {
      throw io.FileSystemException('File not found', absolutePath);
    }
    const maxPreviewBytes = 1024 * 1024;
    final length = file.lengthSync();
    if (length > maxPreviewBytes) {
      throw const io.FileSystemException(
        'Markdown file is larger than the 1 MB inline preview limit',
      );
    }
    return file.readAsStringSync();
  }

  @override
  Widget build(BuildContext context) {
    return Container(
      key: const ValueKey('inline-markdown-artifact-dark-container'),
      width: double.infinity,
      decoration: BoxDecoration(
        color: Colors.transparent,
        borderRadius: BorderRadius.circular(12),
        border: Border.all(color: const Color(0x663b4352)),
      ),
      clipBehavior: Clip.antiAlias,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        mainAxisSize: MainAxisSize.min,
        children: [
          _InlineMarkdownArtifactHeader(
            link: widget.link,
            expanded: _expanded,
            onToggleExpanded: _toggleExpanded,
            onShowArtifactInReview: widget.onShowArtifactInReview,
            onOpenArtifact: widget.onOpenArtifact,
          ),
          AnimatedSize(
            duration: const Duration(milliseconds: 160),
            curve: Curves.easeOutCubic,
            alignment: Alignment.topCenter,
            child: _expanded
                ? _InlineMarkdownArtifactBody(
                    content: _content!,
                    sourceText: widget.sourceText,
                    link: widget.link,
                    workspacePath: widget.workspacePath,
                    onShowArtifactInReview: widget.onShowArtifactInReview,
                    onOpenArtifact: widget.onOpenArtifact,
                  )
                : const SizedBox.shrink(),
          ),
        ],
      ),
    );
  }
}

@visibleForTesting
bool markdownArtifactPreviewDuplicatesAssistant({
  required String artifactMarkdown,
  required String assistantText,
  required ArtifactFileLink link,
}) {
  final artifact = _normalizeMarkdownArtifactPreviewText(artifactMarkdown);
  if (artifact.length < 80) {
    return false;
  }
  var source = _normalizeMarkdownArtifactPreviewText(assistantText);
  final pathKeys = {
    _normalizeMarkdownArtifactPreviewText(link.absolutePath),
    _normalizeMarkdownArtifactPreviewText(link.reviewPath),
    _normalizeMarkdownArtifactPreviewText(link.displayPath),
  }..removeWhere((value) => value.isEmpty);
  for (final pathKey in pathKeys) {
    source = source.replaceAll(pathKey, ' ');
  }
  source = _normalizeMarkdownArtifactPreviewText(source);
  if (source.length < artifact.length) {
    return false;
  }
  return source.contains(artifact);
}

String _normalizeMarkdownArtifactPreviewText(String value) {
  return value
      .trim()
      .replaceAll(RegExp(r'\s+'), ' ')
      .replaceAllMapped(RegExp(r'\s+([,.;:!?])'), (match) => match.group(1)!)
      .toLowerCase();
}

class _InlineMarkdownArtifactHeader extends StatelessWidget {
  const _InlineMarkdownArtifactHeader({
    required this.link,
    required this.expanded,
    required this.onToggleExpanded,
    required this.onShowArtifactInReview,
    required this.onOpenArtifact,
  });

  final ArtifactFileLink link;
  final bool expanded;
  final VoidCallback onToggleExpanded;
  final ValueChanged<String> onShowArtifactInReview;
  final Future<void> Function(String path, ArtifactOpenAction action)
      onOpenArtifact;

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;
    return Material(
      key: const ValueKey('inline-markdown-artifact-dark-header'),
      color: Colors.transparent,
      child: InkWell(
        onTap: onToggleExpanded,
        onSecondaryTapDown: (details) => showArtifactLinkMenu(
          context,
          details.globalPosition,
          link,
          onOpenArtifact,
        ),
        child: Padding(
          padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 9),
          child: Row(
            children: [
              Icon(
                expanded ? Icons.expand_less : Icons.expand_more,
                size: 18,
                color: palette.muted,
              ),
              const SizedBox(width: 6),
              Icon(Icons.description_outlined,
                  size: 16, color: context.tcPalette.text),
              const SizedBox(width: 8),
              Expanded(
                child: Text(
                  link.displayPath,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(
                    color: context.tcPalette.text,
                    fontSize: 12,
                    fontWeight: FontWeight.w700,
                  ),
                ),
              ),
              TextButton.icon(
                onPressed: () => onShowArtifactInReview(link.reviewPath),
                icon: const Icon(Icons.open_in_new, size: 14),
                label: const Text('Open'),
                style: TextButton.styleFrom(
                  visualDensity: VisualDensity.compact,
                  padding: const EdgeInsets.symmetric(horizontal: 8),
                  textStyle: const TextStyle(fontSize: 12),
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }
}

class _InlineMarkdownArtifactBody extends StatelessWidget {
  const _InlineMarkdownArtifactBody({
    required this.content,
    required this.sourceText,
    required this.link,
    required this.workspacePath,
    required this.onShowArtifactInReview,
    required this.onOpenArtifact,
  });

  final Future<String> content;
  final String sourceText;
  final ArtifactFileLink link;
  final String workspacePath;
  final ValueChanged<String> onShowArtifactInReview;
  final Future<void> Function(String path, ArtifactOpenAction action)
      onOpenArtifact;

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;
    final markdownTextColor = palette.conversationText;
    return FutureBuilder<String>(
      future: content,
      builder: (context, snapshot) {
        if (snapshot.connectionState != ConnectionState.done) {
          return const Padding(
            padding: EdgeInsets.all(18),
            child: Center(
              child: SizedBox(
                width: 18,
                height: 18,
                child: CircularProgressIndicator(strokeWidth: 2),
              ),
            ),
          );
        }
        if (snapshot.hasError) {
          return Padding(
            padding: const EdgeInsets.all(14),
            child: Text(
              'Could not display Markdown inline: ${snapshot.error}',
              style: const TextStyle(color: tcRed, fontSize: 12, height: 1.35),
            ),
          );
        }
        final data = snapshot.data ?? '';
        if (markdownArtifactPreviewDuplicatesAssistant(
          artifactMarkdown: data,
          assistantText: sourceText,
          link: link,
        )) {
          return const SizedBox.shrink();
        }
        if (data.trim().isEmpty) {
          return Padding(
            padding: const EdgeInsets.all(14),
            child: Text(
              'Markdown file is empty.',
              style: TextStyle(color: palette.muted, fontSize: 12),
            ),
          );
        }
        return ConstrainedBox(
          constraints: const BoxConstraints(maxHeight: 720),
          child: SingleChildScrollView(
            padding: const EdgeInsets.fromLTRB(14, 12, 14, 16),
            child: _AssistantMarkdownContent(
              text: data,
              selectable: true,
              baseStyle: TextStyle(
                color: markdownTextColor,
                fontWeight: tcConversationFontWeight,
                height: 1.5,
                fontSize: 13,
              ),
              workspacePath: workspacePath,
              syntaxHighlighter:
                  _TasteCodeMarkdownSyntaxHighlighter(context.tcPalette),
              onShowArtifactInReview: onShowArtifactInReview,
              onOpenBrowserTarget: (_) {},
              onOpenArtifact: onOpenArtifact,
            ),
          ),
        );
      },
    );
  }
}

class _AssistantMarkdownBlock extends StatelessWidget {
  const _AssistantMarkdownBlock({
    required this.text,
    required this.selectable,
    required this.baseStyle,
    required this.workspacePath,
    required this.onShowArtifactInReview,
    required this.onOpenBrowserTarget,
    required this.onOpenArtifact,
  });

  final String text;
  final bool selectable;
  final TextStyle baseStyle;
  final String workspacePath;
  final ValueChanged<String> onShowArtifactInReview;
  final ValueChanged<String> onOpenBrowserTarget;
  final Future<void> Function(String path, ArtifactOpenAction action)
      onOpenArtifact;

  @override
  Widget build(BuildContext context) {
    return _AssistantMarkdownContent(
      text: text,
      selectable: selectable,
      baseStyle: baseStyle,
      workspacePath: workspacePath,
      syntaxHighlighter: _TasteCodeMarkdownSyntaxHighlighter(context.tcPalette),
      onShowArtifactInReview: onShowArtifactInReview,
      onOpenBrowserTarget: onOpenBrowserTarget,
      onOpenArtifact: onOpenArtifact,
    );
  }
}

class _StreamingAssistantMarkdownBlock extends StatefulWidget {
  const _StreamingAssistantMarkdownBlock({
    required this.text,
    required this.baseStyle,
    required this.workspacePath,
    required this.onShowArtifactInReview,
    required this.onOpenBrowserTarget,
    required this.onOpenArtifact,
    this.reduceMotion = false,
    this.animateInitial = true,
  });

  final String text;
  final TextStyle baseStyle;
  final String workspacePath;
  final ValueChanged<String> onShowArtifactInReview;
  final ValueChanged<String> onOpenBrowserTarget;
  final Future<void> Function(String path, ArtifactOpenAction action)
      onOpenArtifact;
  final bool reduceMotion;
  final bool animateInitial;

  @override
  State<_StreamingAssistantMarkdownBlock> createState() =>
      _StreamingAssistantMarkdownBlockState();
}

class _StreamingAssistantMarkdownBlockState
    extends State<_StreamingAssistantMarkdownBlock> {
  static const _syntaxHighlightStreamingThreshold = 6000;

  var _generation = 0;
  var _previousLength = 0;
  var _tailStart = 0;
  var _sections = const <String>[];
  var _sectionRenderKeys = const <int>[];

  // The markdown style sheet is expensive to build (MarkdownStyleSheet
  // .fromTheme() + ~30 copyWith calls) and only depends on the theme, palette
  // and base text style — none of which change per token flush. Cache it and
  // recompute only when one of those inputs actually changes, otherwise every
  // streaming rebuild re-runs the whole sheet construction per section.
  MarkdownStyleSheet? _styleSheetCache;
  TextStyle? _styleSheetBaseStyle;
  TasteCodePalette? _styleSheetPalette;
  Brightness? _styleSheetBrightness;

  @override
  void initState() {
    super.initState();
    _previousLength = widget.text.length;
    _tailStart = 0;
    _rebuildSections(resetKeys: true);
  }

  @override
  void didUpdateWidget(covariant _StreamingAssistantMarkdownBlock oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (widget.text == oldWidget.text) {
      return;
    }
    final reset = widget.text.length < _previousLength ||
        !widget.text.startsWith(oldWidget.text);
    if (reset) {
      _generation++;
      _tailStart = widget.text.length;
    } else {
      _tailStart = _commonPrefixLength(oldWidget.text, widget.text);
    }
    _previousLength = widget.text.length;
    _rebuildSections(resetKeys: reset);
  }

  /// Incremental markdown sectioning.
  ///
  /// Instead of returning the entire text as one section (which forces a full
  /// markdown re-parse on every update), we split by line boundaries so only
  /// new lines need to be re-parsed. Completed sections keep a stable key, so
  /// their [State] is preserved and the underlying markdown is not re-parsed.
  void _rebuildSections({required bool resetKeys}) {
    final nextSections = _streamingTextSections(widget.text);
    if (resetKeys) {
      _sectionRenderKeys = [
        for (var index = 0; index < nextSections.length; index++)
          _sectionKeyFor(index),
      ];
    } else if (_sectionRenderKeys.length < nextSections.length) {
      _sectionRenderKeys = [
        ..._sectionRenderKeys,
        for (var index = _sectionRenderKeys.length;
            index < nextSections.length;
            index++)
          _sectionKeyFor(index),
      ];
    } else if (_sectionRenderKeys.length > nextSections.length) {
      _sectionRenderKeys =
          _sectionRenderKeys.take(nextSections.length).toList(growable: false);
    }
    _sections = nextSections;
  }

  int _sectionKeyFor(int index) {
    return Object.hash(_generation, index);
  }

  /// Resolve the markdown style sheet, recomputing only when the theme,
  /// palette or base text style changes — not on every token flush.
  MarkdownStyleSheet _resolveStyleSheet(BuildContext context) {
    final palette = context.tcPalette;
    final brightness = Theme.of(context).brightness;
    if (_styleSheetCache != null &&
        _styleSheetBaseStyle == widget.baseStyle &&
        identical(_styleSheetPalette, palette) &&
        _styleSheetBrightness == brightness) {
      return _styleSheetCache!;
    }
    _styleSheetCache = _assistantMarkdownStyleSheet(context, widget.baseStyle);
    _styleSheetBaseStyle = widget.baseStyle;
    _styleSheetPalette = palette;
    _styleSheetBrightness = brightness;
    return _styleSheetCache!;
  }

  @override
  Widget build(BuildContext context) {
    final sections = _sections;
    if (sections.isEmpty) {
      return const SizedBox.shrink();
    }
    final styleSheet = _resolveStyleSheet(context);
    final enableSyntaxHighlight =
        widget.text.length <= _syntaxHighlightStreamingThreshold;
    final tailStart = _tailStart.clamp(0, widget.text.length);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      mainAxisSize: MainAxisSize.min,
      children: [
        for (var index = 0; index < sections.length; index++)
          _StreamingSectionContainer(
            key: ValueKey(
                'stream-md-section-$_generation-${_sectionRenderKeys[index]}'),
            tailStart: tailStart,
            sectionStart: _streamingSectionStart(sections, index),
            reduceMotion: widget.reduceMotion,
            animateInitial: widget.animateInitial,
            childBuilder: (text) => _AssistantMarkdownContent(
              text: text,
              selectable: false,
              baseStyle: widget.baseStyle,
              workspacePath: widget.workspacePath,
              syntaxHighlighter: enableSyntaxHighlight
                  ? _TasteCodeMarkdownSyntaxHighlighter(context.tcPalette)
                  : null,
              styleSheet: styleSheet,
              onShowArtifactInReview: widget.onShowArtifactInReview,
              onOpenBrowserTarget: widget.onOpenBrowserTarget,
              onOpenArtifact: widget.onOpenArtifact,
            ),
            text: sections[index],
          ),
      ],
    );
  }
}

class _AssistantMarkdownContent extends StatelessWidget {
  const _AssistantMarkdownContent({
    required this.text,
    required this.selectable,
    required this.baseStyle,
    required this.workspacePath,
    required this.onShowArtifactInReview,
    required this.onOpenBrowserTarget,
    required this.onOpenArtifact,
    this.syntaxHighlighter,
    this.styleSheet,
  });

  final String text;
  final bool selectable;
  final TextStyle baseStyle;
  final String workspacePath;
  final SyntaxHighlighter? syntaxHighlighter;
  final MarkdownStyleSheet? styleSheet;
  final ValueChanged<String> onShowArtifactInReview;
  final ValueChanged<String> onOpenBrowserTarget;
  final Future<void> Function(String path, ArtifactOpenAction action)
      onOpenArtifact;

  @override
  Widget build(BuildContext context) {
    final effectiveStyleSheet =
        styleSheet ?? _assistantMarkdownStyleSheet(context, baseStyle);
    final Widget content;
    if (!_markdownContainsMermaidFence(text)) {
      content = _AssistantMarkdownBody(
        text: text,
        selectable: selectable,
        styleSheet: effectiveStyleSheet,
        syntaxHighlighter: syntaxHighlighter,
        workspacePath: workspacePath,
        onShowArtifactInReview: onShowArtifactInReview,
        onOpenBrowserTarget: onOpenBrowserTarget,
        onOpenArtifact: onOpenArtifact,
      );
    } else {
      final blocks = _splitMarkdownArtifactBlocks(text);
      if (blocks.isEmpty) {
        content = const SizedBox.shrink();
      } else {
        content = Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          mainAxisSize: MainAxisSize.min,
          children: [
            for (final block in blocks)
              if (block.isMermaid)
                _MermaidDiagramCard(source: block.content)
              else if (block.content.trim().isNotEmpty)
                _AssistantMarkdownBody(
                  text: block.content,
                  selectable: selectable,
                  styleSheet: effectiveStyleSheet,
                  syntaxHighlighter: syntaxHighlighter,
                  workspacePath: workspacePath,
                  onShowArtifactInReview: onShowArtifactInReview,
                  onOpenBrowserTarget: onOpenBrowserTarget,
                  onOpenArtifact: onOpenArtifact,
                ),
          ],
        );
      }
    }
    return content;
  }
}

class _AssistantMarkdownBody extends StatelessWidget {
  const _AssistantMarkdownBody({
    required this.text,
    required this.selectable,
    required this.styleSheet,
    required this.workspacePath,
    required this.onShowArtifactInReview,
    required this.onOpenBrowserTarget,
    required this.onOpenArtifact,
    this.syntaxHighlighter,
  });

  final String text;
  final bool selectable;
  final MarkdownStyleSheet styleSheet;
  final SyntaxHighlighter? syntaxHighlighter;
  final String workspacePath;
  final ValueChanged<String> onShowArtifactInReview;
  final ValueChanged<String> onOpenBrowserTarget;
  final Future<void> Function(String path, ArtifactOpenAction action)
      onOpenArtifact;

  @override
  Widget build(BuildContext context) {
    final trimmedText = text.trim();
    if (trimmedText.isEmpty) {
      return const SizedBox.shrink();
    }
    return MarkdownBody(
      data: _cachedLinkifiedMarkdown(trimmedText),
      selectable: selectable,
      softLineBreak: true,
      fitContent: false,
      styleSheet: styleSheet,
      syntaxHighlighter: syntaxHighlighter,
      builders: {
        'code': _TasteCodeInlineCodeBuilder(palette: context.tcPalette),
        'pre': _TasteCodeCodeBlockBuilder(
          palette: context.tcPalette,
          syntaxHighlighter: syntaxHighlighter,
          selectable: selectable,
        ),
      },
      imageBuilder: (uri, title, alt) => _AssistantMarkdownImagePreview(
        uri: uri,
        title: title,
        alt: alt,
        workspacePath: workspacePath,
        onOpenArtifact: onOpenArtifact,
      ),
      onTapLink: (_, href, __) => _handleMarkdownHref(
        href,
        workspacePath: workspacePath,
        onShowArtifactInReview: onShowArtifactInReview,
        onOpenBrowserTarget: onOpenBrowserTarget,
      ),
    );
  }
}

class _TasteCodeInlineCodeBuilder extends MarkdownElementBuilder {
  _TasteCodeInlineCodeBuilder({required this.palette});

  final TasteCodePalette palette;

  @override
  Widget? visitElementAfterWithContext(
    BuildContext context,
    md.Element element,
    TextStyle? preferredStyle,
    TextStyle? parentStyle,
  ) {
    final code = element.textContent;
    if (code.isEmpty) {
      return const SizedBox.shrink();
    }
    final style = (preferredStyle ?? parentStyle ?? const TextStyle()).copyWith(
      color: _openWebUiCodeTextColor(palette),
      fontFamily: 'Menlo',
      fontSize: 12,
      height: 1.25,
      backgroundColor: Colors.transparent,
    );
    return Container(
      margin: const EdgeInsets.symmetric(horizontal: 1),
      padding: const EdgeInsets.symmetric(horizontal: 5, vertical: 1.5),
      decoration: BoxDecoration(
        color: _openWebUiCodeHeaderColor(palette),
        borderRadius: BorderRadius.circular(5),
        border: Border.all(color: _openWebUiCodeBorderColor(palette)),
      ),
      child: Text(code, style: style),
    );
  }
}

class _TasteCodeCodeBlockBuilder extends MarkdownElementBuilder {
  _TasteCodeCodeBlockBuilder({
    required this.palette,
    required this.selectable,
    this.syntaxHighlighter,
  });

  final TasteCodePalette palette;
  final SyntaxHighlighter? syntaxHighlighter;
  final bool selectable;

  @override
  bool isBlockElement() => true;

  @override
  Widget? visitElementAfterWithContext(
    BuildContext context,
    md.Element element,
    TextStyle? preferredStyle,
    TextStyle? parentStyle,
  ) {
    final codeElement = element.children
        ?.whereType<md.Element>()
        .cast<md.Element?>()
        .firstWhere(
          (child) => child?.tag == 'code',
          orElse: () => null,
        );
    final code = codeElement?.textContent.trimRight() ?? element.textContent;
    if (code.trim().isEmpty) {
      return const SizedBox.shrink();
    }
    final language = _markdownCodeLanguage(codeElement);
    return _TasteCodeCodeBlock(
      code: code,
      language: language,
      palette: palette,
      syntaxHighlighter: syntaxHighlighter,
      selectable: selectable,
    );
  }
}

class _TasteCodeCodeBlock extends StatefulWidget {
  const _TasteCodeCodeBlock({
    required this.code,
    required this.language,
    required this.palette,
    required this.selectable,
    this.syntaxHighlighter,
  });

  final String code;
  final String language;
  final TasteCodePalette palette;
  final SyntaxHighlighter? syntaxHighlighter;
  final bool selectable;

  @override
  State<_TasteCodeCodeBlock> createState() => _TasteCodeCodeBlockState();
}

class _TasteCodeCodeBlockState extends State<_TasteCodeCodeBlock> {
  var _copied = false;
  Timer? _copiedTimer;

  @override
  void dispose() {
    _copiedTimer?.cancel();
    super.dispose();
  }

  Future<void> _copyCode() async {
    await Clipboard.setData(ClipboardData(text: widget.code));
    if (!mounted) {
      return;
    }
    setState(() => _copied = true);
    _copiedTimer?.cancel();
    _copiedTimer = Timer(const Duration(milliseconds: 1200), () {
      if (mounted) {
        setState(() => _copied = false);
      }
    });
  }

  @override
  Widget build(BuildContext context) {
    final palette = widget.palette;
    final dark = palette.darkPanels;
    final borderColor = _openWebUiCodeBorderColor(palette);
    final headerColor = _openWebUiCodeHeaderColor(palette);
    final bodyColor = _openWebUiCodeBodyColor(palette);
    final muted = _openWebUiCodeMutedColor(palette);
    final label = widget.language.isEmpty ? 'Code' : widget.language;
    final codeStyle = TextStyle(
      color: _openWebUiCodeTextColor(palette),
      fontFamily: 'Menlo',
      fontSize: 12,
      height: 1.5,
      fontWeight: tcConversationFontWeight,
    );
    final codeSpan = widget.syntaxHighlighter?.format(widget.code) ??
        TextSpan(text: widget.code, style: codeStyle);

    return Padding(
      padding: const EdgeInsets.symmetric(vertical: 6),
      child: Container(
        width: double.infinity,
        decoration: BoxDecoration(
          color: bodyColor,
          borderRadius: BorderRadius.circular(10),
          border: Border.all(color: borderColor),
          boxShadow: dark
              ? null
              : const [
                  BoxShadow(
                    color: Color(0x080f172a),
                    blurRadius: 10,
                    offset: Offset(0, 4),
                  ),
                ],
        ),
        clipBehavior: Clip.antiAlias,
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          mainAxisSize: MainAxisSize.min,
          children: [
            Container(
              height: 34,
              padding: const EdgeInsets.only(left: 12, right: 6),
              decoration: BoxDecoration(
                color: headerColor,
                border: Border(bottom: BorderSide(color: borderColor)),
              ),
              child: Row(
                children: [
                  Expanded(
                    child: Text(
                      label,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: TextStyle(
                        color: muted,
                        fontSize: 11,
                        fontWeight: tcAppFontWeight,
                        letterSpacing: 0.2,
                      ),
                    ),
                  ),
                  Tooltip(
                    message: _copied ? 'Copied' : 'Copy code',
                    waitDuration: const Duration(milliseconds: 350),
                    child: Material(
                      color: Colors.transparent,
                      child: InkWell(
                        borderRadius: BorderRadius.circular(6),
                        onTap: _copyCode,
                        child: Padding(
                          padding: const EdgeInsets.symmetric(
                            horizontal: 8,
                            vertical: 5,
                          ),
                          child: Row(
                            mainAxisSize: MainAxisSize.min,
                            children: [
                              Icon(
                                _copied
                                    ? Icons.check_rounded
                                    : Icons.copy_rounded,
                                size: 14,
                                color: _copied
                                    ? (dark
                                        ? const Color(0xff86efac)
                                        : const Color(0xff16a34a))
                                    : muted,
                              ),
                              const SizedBox(width: 5),
                              Text(
                                _copied ? 'Copied' : 'Copy',
                                style: TextStyle(
                                  color: _copied
                                      ? (dark
                                          ? const Color(0xff86efac)
                                          : const Color(0xff16a34a))
                                      : muted,
                                  fontSize: 11,
                                  fontWeight: tcAppFontWeight,
                                ),
                              ),
                            ],
                          ),
                        ),
                      ),
                    ),
                  ),
                ],
              ),
            ),
            SingleChildScrollView(
              scrollDirection: Axis.horizontal,
              padding: const EdgeInsets.fromLTRB(12, 11, 12, 12),
              child: widget.selectable
                  ? SelectableText.rich(
                      codeSpan,
                      style: codeStyle,
                    )
                  : RichText(
                      text: codeSpan,
                      textScaler: MediaQuery.textScalerOf(context),
                    ),
            ),
          ],
        ),
      ),
    );
  }
}

String _markdownCodeLanguage(md.Element? codeElement) {
  final className = codeElement?.attributes['class']?.trim() ?? '';
  if (className.isEmpty) {
    return '';
  }
  for (final token in className.split(RegExp(r'\s+'))) {
    final lower = token.toLowerCase();
    if (lower.startsWith('language-')) {
      return token.substring('language-'.length).trim();
    }
    if (lower.startsWith('lang-')) {
      return token.substring('lang-'.length).trim();
    }
  }
  return '';
}

bool _markdownContainsMermaidFence(String markdown) {
  if (!markdown.toLowerCase().contains('mermaid')) {
    return false;
  }
  return RegExp(
    r'^\s{0,3}(?:```|~~~)\s*mermaid\s*$',
    multiLine: true,
    caseSensitive: false,
  ).hasMatch(markdown);
}

class _AssistantMarkdownImagePreview extends StatelessWidget {
  const _AssistantMarkdownImagePreview({
    required this.uri,
    required this.title,
    required this.alt,
    required this.workspacePath,
    required this.onOpenArtifact,
  });

  final Uri uri;
  final String? title;
  final String? alt;
  final String workspacePath;
  final Future<void> Function(String path, ArtifactOpenAction action)
      onOpenArtifact;

  @override
  Widget build(BuildContext context) {
    final ref = _markdownImageAssetRef(uri, workspacePath);
    if (ref.path.isEmpty && ref.url.isEmpty) {
      return const SizedBox.shrink();
    }
    return Padding(
      padding: const EdgeInsets.symmetric(vertical: 8),
      child: _ToolImageAssetCard(
        imageRef: ref,
        runtimeBaseUrl: '',
        labelOverride: _markdownImageLabel(uri, title, alt, ref),
        onOpenArtifact: onOpenArtifact,
      ),
    );
  }
}

_ToolImageAssetRef _markdownImageAssetRef(Uri uri, String workspacePath) {
  if (uri.hasScheme) {
    final scheme = uri.scheme.toLowerCase();
    if (scheme == 'file') {
      return _ToolImageAssetRef(path: uri.toFilePath(), url: '');
    }
    if (scheme == 'http' || scheme == 'https') {
      return _ToolImageAssetRef(path: '', url: uri.toString());
    }
    return _ToolImageAssetRef(path: '', url: uri.toString());
  }
  final raw = Uri.decodeFull(uri.toString()).trim();
  if (raw.isEmpty) {
    return const _ToolImageAssetRef(path: '', url: '');
  }
  return _ToolImageAssetRef(
    path: artifactAbsolutePath(raw, workspacePath),
    url: '',
  );
}

String _markdownImageLabel(
  Uri uri,
  String? title,
  String? alt,
  _ToolImageAssetRef ref,
) {
  for (final value in [title, alt]) {
    final trimmed = value?.trim() ?? '';
    if (trimmed.isNotEmpty) {
      return trimmed;
    }
  }
  return _toolImageAssetLabel(ref);
}

void _handleMarkdownHref(
  String? href, {
  required String workspacePath,
  required ValueChanged<String> onShowArtifactInReview,
  required ValueChanged<String> onOpenBrowserTarget,
}) {
  final value = href?.trim();
  if (value == null || value.isEmpty) {
    return;
  }
  if (isHttpUrl(value)) {
    onOpenBrowserTarget(value);
    return;
  }
  final artifactPath = markdownArtifactPath(value, workspacePath);
  if (artifactPath.isNotEmpty) {
    if (isBrowserPreviewablePath(artifactPath)) {
      onOpenBrowserTarget(artifactPath);
      return;
    }
    onShowArtifactInReview(artifactPath);
    return;
  }
  _copyMarkdownHref(value);
}

void _copyMarkdownHref(String? href) {
  final value = href?.trim();
  if (value == null || value.isEmpty) {
    return;
  }
  Clipboard.setData(ClipboardData(text: value));
}

final _linkifiedMarkdownCache = <String, String>{};
final _linkifiedMarkdownCacheOrder = <String>[];
const _linkifiedMarkdownCacheLimit = 96;

String _cachedLinkifiedMarkdown(String markdown) {
  if (markdown.isEmpty ||
      (!markdown.contains('http://') && !markdown.contains('https://'))) {
    return markdown;
  }
  final cached = _linkifiedMarkdownCache[markdown];
  if (cached != null) {
    return cached;
  }
  final value = linkifyBareHttpUrlsForMarkdown(markdown);
  _linkifiedMarkdownCache[markdown] = value;
  _linkifiedMarkdownCacheOrder.add(markdown);
  while (_linkifiedMarkdownCacheOrder.length > _linkifiedMarkdownCacheLimit) {
    _linkifiedMarkdownCache.remove(_linkifiedMarkdownCacheOrder.removeAt(0));
  }
  return value;
}

String linkifyBareHttpUrlsForMarkdown(String markdown) {
  if (markdown.isEmpty ||
      (!markdown.contains('http://') && !markdown.contains('https://'))) {
    return markdown;
  }
  final buffer = StringBuffer();
  var inFence = false;
  final lines = markdown.split('\n');
  for (var index = 0; index < lines.length; index += 1) {
    final line = lines[index];
    if (line.trimLeft().startsWith('```')) {
      buffer.write(line);
      inFence = !inFence;
    } else {
      buffer.write(inFence ? line : _linkifyBareHttpUrlsInLine(line));
    }
    if (index < lines.length - 1) {
      buffer.write('\n');
    }
  }
  return buffer.toString();
}

String _linkifyBareHttpUrlsInLine(String line) {
  const sentry = '\u0007';
  if (!line.contains('http://') && !line.contains('https://')) {
    return line;
  }
  final buffer = StringBuffer();
  var index = 0;
  for (final match in _linkifyUrlRe.allMatches(line)) {
    final start = match.start;
    final end = match.end;
    if (_isInsideInlineCode(line, start) ||
        _isAlreadyMarkdownLinkUrl(line, start, end) ||
        _isAlreadyAutolinked(line, start, end)) {
      buffer
        ..write(line.substring(index, start))
        ..write(match.group(0));
      index = end;
      continue;
    }
    final rawUrl = match.group(0)!;
    final trailing = _splitTrailingUrlPunctuation(rawUrl);
    final url = trailing.$1;
    if (url.isEmpty) {
      buffer
        ..write(line.substring(index, start))
        ..write(rawUrl);
      index = end;
      continue;
    }
    buffer
      ..write(line.substring(index, start))
      ..write('[')
      ..write(url.replaceAll(']', r'\]'))
      ..write('](')
      ..write(url.replaceAll(')', r'\)'))
      ..write(')')
      ..write(trailing.$2.replaceAll(sentry, ''));
    index = end;
  }
  buffer.write(line.substring(index));
  return buffer.toString();
}

(String, String) _splitTrailingUrlPunctuation(String rawUrl) {
  var url = rawUrl;
  var trailing = '';
  while (url.isNotEmpty && _trailingUrlPunctRe.hasMatch(url[url.length - 1])) {
    trailing = url[url.length - 1] + trailing;
    url = url.substring(0, url.length - 1);
  }
  return (url, trailing);
}

bool _isInsideInlineCode(String line, int offset) {
  var ticks = 0;
  for (var i = 0; i < offset; i += 1) {
    if (line.codeUnitAt(i) == 0x60) {
      ticks += 1;
    }
  }
  return ticks.isOdd;
}

bool _isAlreadyMarkdownLinkUrl(String line, int start, int end) {
  return start > 0 &&
      line[start - 1] == '(' &&
      end < line.length &&
      line[end] == ')' &&
      line.substring(0, start).lastIndexOf('](') >= 0;
}

bool _isAlreadyAutolinked(String line, int start, int end) {
  return start > 0 &&
      line[start - 1] == '<' &&
      end < line.length &&
      line[end] == '>';
}

Color _openWebUiCodeBodyColor(TasteCodePalette palette) =>
    palette.darkPanels ? const Color(0xff171717) : const Color(0xfff9fafb);

Color _openWebUiCodeHeaderColor(TasteCodePalette palette) =>
    palette.darkPanels ? const Color(0xff202123) : const Color(0xfff3f4f6);

Color _openWebUiCodeBorderColor(TasteCodePalette palette) =>
    palette.darkPanels ? const Color(0x1fffffff) : const Color(0x1f000000);

Color _openWebUiCodeMutedColor(TasteCodePalette palette) =>
    palette.darkPanels ? const Color(0xffd1d5db) : const Color(0xff6b7280);

Color _openWebUiCodeTextColor(TasteCodePalette palette) =>
    palette.darkPanels ? const Color(0xffe5e7eb) : const Color(0xff111827);

MarkdownStyleSheet _assistantMarkdownStyleSheet(
  BuildContext context,
  TextStyle baseStyle,
) {
  final palette = context.tcPalette;
  final markdownTextColor = palette.conversationText;
  final codeTextColor = _openWebUiCodeTextColor(palette);
  final markdownBorderColor = _openWebUiCodeBorderColor(palette);
  final body = baseStyle.copyWith(
    color: markdownTextColor,
    fontWeight: tcConversationFontWeight,
    fontSize: tcAssistantBodyFontSize,
  );
  final compact = body.copyWith(fontSize: tcAssistantBodyFontSize);
  final code = body.copyWith(
    color: codeTextColor,
    fontFamily: 'Menlo',
    fontSize: tcAssistantBodyFontSize,
    height: 1.45,
  );

  return MarkdownStyleSheet.fromTheme(Theme.of(context)).copyWith(
    p: body,
    pPadding: const EdgeInsets.only(bottom: 7),
    a: body.copyWith(
      color: palette.darkPanels ? palette.text : tcChatAccentBlueDark,
      decoration: TextDecoration.underline,
      decorationColor:
          palette.darkPanels ? palette.muted : tcChatAccentBlueDark,
    ),
    em: body.copyWith(color: palette.muted, fontStyle: FontStyle.italic),
    strong:
        body.copyWith(fontWeight: tcAppFontWeight, color: markdownTextColor),
    del: body.copyWith(
      color: palette.muted,
      decoration: TextDecoration.lineThrough,
    ),
    h1: body.copyWith(fontSize: 14, color: markdownTextColor),
    h2: body.copyWith(fontSize: 14, color: markdownTextColor),
    h3: body.copyWith(fontSize: 14, color: markdownTextColor),
    h4: body.copyWith(fontSize: 14, color: markdownTextColor),
    h5: compact,
    h6: compact.copyWith(color: palette.muted),
    h1Padding: const EdgeInsets.only(top: 4, bottom: 8),
    h2Padding: const EdgeInsets.only(top: 4, bottom: 7),
    h3Padding: const EdgeInsets.only(top: 2, bottom: 6),
    h4Padding: const EdgeInsets.only(top: 2, bottom: 5),
    h5Padding: const EdgeInsets.only(bottom: 5),
    h6Padding: const EdgeInsets.only(bottom: 5),
    code: code,
    codeblockPadding: EdgeInsets.zero,
    codeblockDecoration: const BoxDecoration(color: Colors.transparent),
    blockquote: body.copyWith(color: palette.muted),
    blockquotePadding: const EdgeInsets.fromLTRB(10, 8, 10, 8),
    blockquoteDecoration: BoxDecoration(
      color: Colors.transparent,
      border: Border(left: BorderSide(color: palette.selectedBorder, width: 2)),
      borderRadius: BorderRadius.circular(6),
    ),
    listBullet: body.copyWith(color: markdownTextColor),
    listIndent: 20,
    listBulletPadding: const EdgeInsets.only(right: 6),
    checkbox: body.copyWith(color: markdownTextColor),
    tableHead: compact.copyWith(color: markdownTextColor),
    tableBody: compact,
    tableBorder: TableBorder.all(color: markdownBorderColor),
    tableCellsPadding: const EdgeInsets.symmetric(horizontal: 8, vertical: 6),
    tableHeadCellsPadding:
        const EdgeInsets.symmetric(horizontal: 8, vertical: 6),
    tableCellsDecoration: const BoxDecoration(color: Colors.transparent),
    tableHeadCellsDecoration: const BoxDecoration(color: Colors.transparent),
    horizontalRuleDecoration: BoxDecoration(
      border: Border(top: BorderSide(color: markdownBorderColor)),
    ),
    blockSpacing: 7,
  );
}

class _TasteCodeMarkdownSyntaxHighlighter extends SyntaxHighlighter {
  _TasteCodeMarkdownSyntaxHighlighter(this.palette);

  final TasteCodePalette palette;

  TextStyle get _base => TextStyle(
        color: _openWebUiCodeTextColor(palette),
        fontFamily: 'Menlo',
        fontSize: tcAssistantBodyFontSize,
        height: 1.45,
        fontWeight: tcConversationFontWeight,
      );

  @override
  TextSpan format(String source) {
    return TextSpan(
      style: _base,
      children: _diffCodeSpans(source, palette),
    );
  }
}

String assistantVisibleStreamingText(String text) {
  if (text.trim().isEmpty) {
    return '';
  }
  final lines = _assistantMarkdownLines(text);
  var visibleEnd = 0;
  var index = 0;

  bool hasLineAfter(int lineIndex) => lineIndex + 1 < lines.length;

  while (index < lines.length) {
    final line = lines[index];
    if (line.content.trim().isEmpty) {
      if (visibleEnd >= line.start) {
        visibleEnd = line.end;
      }
      index += 1;
      continue;
    }

    final fenceMarker = _assistantFenceMarker(line.content);
    if (fenceMarker.isNotEmpty) {
      var cursor = index + 1;
      var closedAt = -1;
      while (cursor < lines.length) {
        if (_assistantFenceMarker(lines[cursor].content) == fenceMarker) {
          closedAt = cursor;
          break;
        }
        cursor += 1;
      }
      if (closedAt < 0) {
        break;
      }
      visibleEnd = lines[closedAt].end;
      index = closedAt + 1;
      continue;
    }

    if (_assistantIsHeading(line.content) ||
        _assistantIsThematicBreak(line.content)) {
      if (line.terminator.isEmpty && hasLineAfter(index)) {
        break;
      }
      visibleEnd = line.end;
      index += 1;
      continue;
    }

    if (_assistantIsListLine(line.content) ||
        _assistantIsBlockquoteLine(line.content)) {
      final isBlockquote = _assistantIsBlockquoteLine(line.content);
      var cursor = index;
      while (cursor < lines.length) {
        final current = lines[cursor].content;
        if (current.trim().isEmpty) {
          break;
        }
        if (isBlockquote
            ? !_assistantIsBlockquoteLine(current)
            : !_assistantIsListLine(current)) {
          break;
        }
        cursor += 1;
      }
      if (cursor < lines.length && lines[cursor].content.trim().isEmpty) {
        visibleEnd = lines[cursor].end;
        index = cursor + 1;
        continue;
      }
      break;
    }

    if (_assistantIsTableLine(line.content)) {
      var cursor = index;
      var hasSeparator = false;
      while (cursor < lines.length &&
          lines[cursor].content.trim().isNotEmpty &&
          _assistantIsTableLine(lines[cursor].content)) {
        if (cursor > index &&
            _assistantIsTableSeparator(lines[cursor].content)) {
          hasSeparator = true;
        }
        cursor += 1;
      }
      if (hasSeparator &&
          cursor < lines.length &&
          lines[cursor].content.trim().isEmpty) {
        visibleEnd = lines[cursor].end;
        index = cursor + 1;
        continue;
      }
      break;
    }

    final paragraphStart = line.start;
    var paragraphEnd = line.end;
    var cursor = index + 1;
    while (cursor < lines.length) {
      final current = lines[cursor];
      if (current.content.trim().isEmpty ||
          _assistantFenceMarker(current.content).isNotEmpty ||
          _assistantIsHeading(current.content) ||
          _assistantIsThematicBreak(current.content) ||
          _assistantIsListLine(current.content) ||
          _assistantIsBlockquoteLine(current.content) ||
          _assistantIsTableLine(current.content)) {
        break;
      }
      paragraphEnd = current.end;
      cursor += 1;
    }
    final sentenceEnd = _assistantLastCompleteSentenceEnd(
      text,
      start: paragraphStart,
      end: paragraphEnd,
    );
    if (sentenceEnd > 0) {
      visibleEnd = sentenceEnd;
      index = cursor;
      continue;
    }
    break;
  }

  return visibleEnd <= 0 ? '' : text.substring(0, visibleEnd);
}

class AssistantStreamingTextBufferSplit {
  const AssistantStreamingTextBufferSplit({
    required this.releasableText,
    required this.heldText,
  });

  final String releasableText;
  final String heldText;
}

AssistantStreamingTextBufferSplit assistantStreamingTextBufferSplit(
  String text, {
  bool force = false,
}) {
  if (text.isEmpty) {
    return const AssistantStreamingTextBufferSplit(
      releasableText: '',
      heldText: '',
    );
  }
  if (force) {
    return AssistantStreamingTextBufferSplit(
      releasableText: text,
      heldText: '',
    );
  }
  final releasableText = assistantVisibleStreamingText(text);
  if (releasableText.isEmpty) {
    return AssistantStreamingTextBufferSplit(
      releasableText: '',
      heldText: text,
    );
  }
  return AssistantStreamingTextBufferSplit(
    releasableText: releasableText,
    heldText: text.substring(releasableText.length),
  );
}

int _assistantLastCompleteSentenceEnd(
  String text, {
  required int start,
  required int end,
}) {
  final safeStart = math.max(0, math.min(start, text.length));
  final safeEnd = math.max(safeStart, math.min(end, text.length));
  var visibleEnd = 0;
  for (var index = safeStart; index < safeEnd; index += 1) {
    final unit = text.codeUnitAt(index);
    if (!_assistantIsSentenceTerminal(unit)) {
      continue;
    }
    var cursor = index + 1;
    while (cursor < safeEnd &&
        _assistantIsSentenceCloser(text.codeUnitAt(cursor))) {
      cursor += 1;
    }
    if (cursor < safeEnd &&
        !_assistantIsSentenceBoundaryAfter(text.codeUnitAt(cursor))) {
      continue;
    }
    while (cursor < safeEnd &&
        _assistantIsSentenceBoundaryAfter(text.codeUnitAt(cursor))) {
      cursor += 1;
    }
    visibleEnd = cursor;
  }
  return visibleEnd;
}

bool _assistantIsSentenceTerminal(int codeUnit) {
  return codeUnit == 0x2e || // .
      codeUnit == 0x21 || // !
      codeUnit == 0x3f || // ?
      codeUnit == 0x2026 || // …
      codeUnit == 0x3002 || // 。
      codeUnit == 0xff01 || // ！
      codeUnit == 0xff1f; // ？
}

bool _assistantIsSentenceCloser(int codeUnit) {
  return codeUnit == 0x22 || // "
      codeUnit == 0x27 || // '
      codeUnit == 0x29 || // )
      codeUnit == 0x5d || // ]
      codeUnit == 0x7d || // }
      codeUnit == 0x2019 || // ’
      codeUnit == 0x201d || // ”
      codeUnit == 0x300d || // 」
      codeUnit == 0x300f; // 』
}

bool _assistantIsSentenceBoundaryAfter(int codeUnit) {
  return codeUnit == 0x20 ||
      codeUnit == 0x09 ||
      codeUnit == 0x0a ||
      codeUnit == 0x0d;
}

class _AssistantMarkdownLine {
  const _AssistantMarkdownLine({
    required this.start,
    required this.end,
    required this.text,
    required this.content,
    required this.terminator,
  });

  final int start;
  final int end;
  final String text;
  final String content;
  final String terminator;
}

List<_AssistantMarkdownLine> _assistantMarkdownLines(String text) {
  final lines = <_AssistantMarkdownLine>[];
  for (final match in _assistantLineRe.allMatches(text)) {
    final raw = match.group(0) ?? '';
    if (raw.isEmpty && match.start == text.length) {
      continue;
    }
    final terminator =
        _assistantLineTerminatorRe.firstMatch(raw)?.group(0) ?? '';
    final content = terminator.isEmpty
        ? raw
        : raw.substring(0, raw.length - terminator.length);
    lines.add(_AssistantMarkdownLine(
      start: match.start,
      end: match.end,
      text: raw,
      content: content,
      terminator: terminator,
    ));
  }
  return lines;
}

String _assistantFenceMarker(String line) {
  final trimmed = line.trimLeft();
  if (trimmed.startsWith('```')) {
    return '```';
  }
  if (trimmed.startsWith('~~~')) {
    return '~~~';
  }
  return '';
}

// Compiled once and reused across streaming flushes. These helpers run
// per-line on every coalesced text flush (~80-160ms), so recompiling the
// patterns each call was a meaningful source of jank on long replies.
final RegExp _assistantHeadingRe = RegExp(r'^\s{0,3}#{1,6}\s+\S');
final RegExp _assistantThematicBreakRe = RegExp(r'^([-*_])(?:\s*\1){2,}$');
final RegExp _assistantListLineRe =
    RegExp(r'^\s{0,3}(?:[-*+]\s+|\d+[.)]\s+)\S');
final RegExp _assistantBlockquoteRe = RegExp(r'^\s{0,3}>\s?.*');
final RegExp _assistantTableSeparatorAlignedRe = RegExp(r'^:?-{3,}:?$');
final RegExp _assistantTableSeparatorDashedRe = RegExp(r'^-{1,}$');
// Used by linkifyBareHttpUrlsForMarkdown and its trailing-punctuation trim,
// which run on markdown rebuilds whenever the assistant text contains URLs.
final RegExp _linkifyUrlRe = RegExp(r'''https?://[^\s<>()\[\]{}"']+''');
final RegExp _trailingUrlPunctRe = RegExp(r'[.,!?;:]');
// Used by _assistantMarkdownLines, which walks the full accumulated streaming
// text on every flush to split it into lines.
final RegExp _assistantLineRe = RegExp(r'[^\r\n]*(?:\r\n|\n|\r|$)');
final RegExp _assistantLineTerminatorRe = RegExp(r'(\r\n|\n|\r)$');

bool _assistantIsHeading(String line) {
  return _assistantHeadingRe.hasMatch(line);
}

bool _assistantIsThematicBreak(String line) {
  final trimmed = line.trim();
  return _assistantThematicBreakRe.hasMatch(trimmed);
}

bool _assistantIsListLine(String line) {
  return _assistantListLineRe.hasMatch(line);
}

bool _assistantIsBlockquoteLine(String line) {
  return _assistantBlockquoteRe.hasMatch(line);
}

bool _assistantIsTableLine(String line) {
  final trimmed = line.trim();
  return trimmed.startsWith('|') &&
      trimmed.endsWith('|') &&
      trimmed.length >= 3;
}

bool _assistantIsTableSeparator(String line) {
  final trimmed = line.trim();
  if (!_assistantIsTableLine(trimmed)) {
    return false;
  }
  final cells = trimmed.substring(1, trimmed.length - 1).split('|');
  if (cells.isEmpty) {
    return false;
  }
  return cells.every((cell) {
    final value = cell.trim();
    return _assistantTableSeparatorAlignedRe.hasMatch(value) ||
        _assistantTableSeparatorDashedRe.hasMatch(value);
  });
}

class AssistantRevealProfile {
  const AssistantRevealProfile({
    required this.maxBlur,
    required this.duration,
    required this.translateY,
    required this.initialOpacity,
  });

  final double maxBlur;
  final Duration duration;
  final double translateY;
  final double initialOpacity;
}

AssistantRevealProfile assistantRevealProfileForTextLength(int textLength) {
  final length = math.max(0, textLength);
  if (length >= 60000) {
    return const AssistantRevealProfile(
      maxBlur: 0.35,
      duration: Duration(milliseconds: 240),
      translateY: 0,
      initialOpacity: 0.92,
    );
  }
  if (length >= 12000) {
    return const AssistantRevealProfile(
      maxBlur: 0.65,
      duration: Duration(milliseconds: 320),
      translateY: 0.5,
      initialOpacity: 0.88,
    );
  }
  if (length >= 2500) {
    return const AssistantRevealProfile(
      maxBlur: 1.2,
      duration: Duration(milliseconds: 430),
      translateY: 2,
      initialOpacity: 0.76,
    );
  }
  return const AssistantRevealProfile(
    maxBlur: 2.4,
    duration: Duration(milliseconds: 680),
    translateY: 5,
    initialOpacity: 0.58,
  );
}

class AssistantBlurryReveal extends StatefulWidget {
  const AssistantBlurryReveal({
    super.key,
    required this.child,
    required this.revealKey,
    required this.textLength,
    required this.isStreaming,
    this.reduceMotion = false,
  });

  final Widget child;
  final Object revealKey;
  final int textLength;
  final bool isStreaming;
  final bool reduceMotion;

  @override
  State<AssistantBlurryReveal> createState() => _AssistantBlurryRevealState();
}

class _AssistantBlurryRevealState extends State<AssistantBlurryReveal>
    with SingleTickerProviderStateMixin {
  late final AnimationController _controller;

  @override
  void initState() {
    super.initState();
    _controller = AnimationController(
      vsync: this,
      duration: assistantRevealProfileForTextLength(widget.textLength).duration,
    );
    if (!widget.isStreaming ||
        _assistantRevealWasRemembered('blur', widget.revealKey)) {
      _controller.value = 1;
    } else {
      _controller.forward();
    }
    _controller.addStatusListener(_rememberCompletedReveal);
  }

  @override
  void didUpdateWidget(covariant AssistantBlurryReveal oldWidget) {
    super.didUpdateWidget(oldWidget);
    final profile = assistantRevealProfileForTextLength(widget.textLength);
    _controller.duration = profile.duration;
    if (!widget.isStreaming) {
      if (_controller.isAnimating) {
        _controller.stop();
      }
      _controller.value = 1;
      _rememberAssistantReveal('blur', widget.revealKey);
      return;
    }
    if (!oldWidget.isStreaming || widget.revealKey != oldWidget.revealKey) {
      if (_assistantRevealWasRemembered('blur', widget.revealKey)) {
        _controller
          ..stop()
          ..value = 1;
      } else {
        _controller
          ..reset()
          ..forward();
      }
    }
  }

  void _rememberCompletedReveal(AnimationStatus status) {
    if (status == AnimationStatus.completed) {
      _rememberAssistantReveal('blur', widget.revealKey);
    }
  }

  @override
  void dispose() {
    _controller.removeStatusListener(_rememberCompletedReveal);
    if (_controller.value >= 1) {
      _rememberAssistantReveal('blur', widget.revealKey);
    }
    _controller.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final profile = assistantRevealProfileForTextLength(widget.textLength);
    return AnimatedBuilder(
      animation: _controller,
      builder: (context, child) {
        final rawValue = _controller.value.clamp(0.0, 1.0);
        final blurValue = Curves.easeOutQuart.transform(rawValue);
        final motionValue = Curves.easeOutCubic.transform(rawValue);
        final opacityValue = Curves.easeOutCubic.transform(rawValue);
        final blur =
            widget.reduceMotion ? 0.0 : (1 - blurValue) * profile.maxBlur;
        final translateY = (1 - motionValue) * profile.translateY;
        final opacity = ui.lerpDouble(
              profile.initialOpacity,
              1,
              opacityValue,
            ) ??
            1;
        final revealedChild = blur <= 0.01
            ? child
            : ImageFiltered(
                imageFilter: ui.ImageFilter.blur(sigmaX: blur, sigmaY: blur),
                child: child,
              );
        return Transform.translate(
          offset: Offset(0, translateY),
          child: Opacity(
            key: const ValueKey('assistant-blurry-reveal-opacity'),
            opacity: opacity.clamp(0.0, 1.0),
            child: revealedChild,
          ),
        );
      },
      child: widget.child,
    );
  }
}

class _StreamingAnswerRevealFrame extends StatelessWidget {
  const _StreamingAnswerRevealFrame({
    required this.child,
    required this.isStreaming,
  });

  final Widget child;
  final bool isStreaming;

  @override
  Widget build(BuildContext context) {
    return Stack(
      clipBehavior: Clip.none,
      children: [
        child,
        if (isStreaming)
          Positioned(
            left: 0,
            right: 0,
            bottom: -2,
            child: IgnorePointer(
              child: _StreamingAnswerGlow(color: context.tcPalette.surface),
            ),
          ),
      ],
    );
  }
}

class _StreamingAnswerGlow extends StatefulWidget {
  const _StreamingAnswerGlow({required this.color});

  final Color color;

  @override
  State<_StreamingAnswerGlow> createState() => _StreamingAnswerGlowState();
}

class _StreamingAnswerGlowState extends State<_StreamingAnswerGlow>
    with SingleTickerProviderStateMixin {
  late final AnimationController _controller;

  @override
  void initState() {
    super.initState();
    _controller = AnimationController(
      vsync: this,
      duration: const Duration(milliseconds: 1800),
    )..repeat(reverse: true);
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
      builder: (context, child) {
        final opacity = ui.lerpDouble(
                0.20, 0.38, Curves.easeInOut.transform(_controller.value)) ??
            0.28;
        return Opacity(opacity: opacity, child: child);
      },
      child: SizedBox(
        height: 26,
        child: DecoratedBox(
          decoration: BoxDecoration(
            gradient: LinearGradient(
              begin: Alignment.topCenter,
              end: Alignment.bottomCenter,
              colors: [
                widget.color.withValues(alpha: 0),
                widget.color.withValues(alpha: 0.92),
              ],
            ),
          ),
        ),
      ),
    );
  }
}

typedef _StreamingSectionChildBuilder = Widget Function(String text);

class _StreamingSectionContainer extends StatefulWidget {
  const _StreamingSectionContainer({
    super.key,
    required this.text,
    required this.tailStart,
    required this.sectionStart,
    required this.childBuilder,
    this.reduceMotion = false,
  });

  final String text;
  final int tailStart;
  final int sectionStart;
  final _StreamingSectionChildBuilder childBuilder;
  final bool reduceMotion;

  @override
  State<_StreamingSectionContainer> createState() =>
      _StreamingSectionContainerState();
}

class _StreamingSectionContainerState extends State<_StreamingSectionContainer>
    with SingleTickerProviderStateMixin {
  late final AnimationController _controller;
  List<int> _revealStops = const <int>[];
  var _revealStart = 0;
  var _lastText = '';
  // 🚀 Performance: Cache word reveal stops to avoid re-computation
  String? _revealStopsText;
  List<int>? _revealStopsCached;
  // 🚀 Performance: Cached child widget to avoid re-parsing on every frame.
  // The full-reveal child is keyed by full-text identity; the partial-reveal
  // child is keyed by the exact visible substring, because the reveal
  // animation advances through discrete word stops and many consecutive frames
  // share the same visible prefix — re-parsing it each frame is the dominant
  // per-frame cost during streaming.
  Widget? _cachedChild;
  int _cachedChildTextLength = -1;
  Widget? _cachedPartialChild;
  String _cachedPartialChildText = '';

  @override
  void initState() {
    super.initState();
    _controller = AnimationController(vsync: this);
    _lastText = widget.text;
    _configureReveal(from: widget.text.length, animate: false);
  }

  void _configureReveal({required int from, required bool animate}) {
    _revealStart = from.clamp(0, widget.text.length);
    // 🚀 Performance: Cache word reveal stops by text content
    if (_revealStopsText == widget.text && _revealStopsCached != null) {
      _revealStops = _revealStopsCached!;
    } else {
      _revealStops = _wordRevealStops(widget.text, _revealStart);
      _revealStopsText = widget.text;
      _revealStopsCached = _revealStops;
    }
    if (_revealStops.isEmpty && _revealStart < widget.text.length) {
      _revealStops = <int>[widget.text.length];
    }
    if (!animate || _revealStops.isEmpty) {
      _controller.stop();
      _controller.value = 1;
      return;
    }
    _controller
      ..duration = _wordRevealDuration(_revealStops.length)
      ..reset()
      ..forward();
  }

  @override
  void didUpdateWidget(covariant _StreamingSectionContainer oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (widget.text == oldWidget.text) {
      return;
    }
    _revealStopsText = null; // Invalidate reveal stops cache
    _revealStopsCached = null;
    _cachedPartialChild = null; // Invalidate partial reveal parse cache
    _cachedPartialChildText = '';
    final localTailStart =
        (widget.tailStart - widget.sectionStart).clamp(0, widget.text.length);
    final shouldSmoothAppend = localTailStart > 0 &&
        localTailStart < widget.text.length &&
        widget.text.startsWith(oldWidget.text.substring(
          0,
          math.min(oldWidget.text.length, localTailStart),
        ));
    _lastText = widget.text;
    if (!shouldSmoothAppend) {
      _configureReveal(from: 0, animate: widget.text.trim().isNotEmpty);
      return;
    }
    _configureReveal(from: localTailStart, animate: true);
  }

  @override
  void dispose() {
    _controller.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    if (_revealStops.isEmpty || _lastText != widget.text) {
      return widget.childBuilder(widget.text);
    }
    // 🚀 Performance: Cache child widget result to avoid re-parsing on every animation frame
    final needsChildRebuild = _cachedChildTextLength != _lastText.length;
    if (needsChildRebuild) {
      _cachedChild = widget.childBuilder(_lastText);
      _cachedChildTextLength = _lastText.length;
    }
    final cachedChild = _cachedChild;
    return AnimatedBuilder(
      animation: _controller,
      builder: (context, _) {
        final eased = Curves.easeOutCubic.transform(
          _controller.value.clamp(0.0, 1.0),
        );
        final stopIndex =
            (eased * _revealStops.length).ceil().clamp(0, _revealStops.length);
        final visibleEnd = stopIndex <= 0
            ? _revealStart
            : _revealStops[stopIndex - 1].clamp(0, widget.text.length);
        // During reveal animation with partial text visible, we must re-parse
        // the subset — but the reveal advances through discrete word stops, so
        // consecutive frames often share the same visible prefix. Cache the
        // parsed partial widget by its visible text to avoid re-parsing it on
        // every animation frame (the dominant per-frame cost during streaming).
        final visibleText = widget.text.substring(0, visibleEnd);
        final Widget child;
        if (visibleEnd >= widget.text.length &&
            !needsChildRebuild &&
            cachedChild != null) {
          child = cachedChild;
        } else if (_cachedPartialChildText == visibleText &&
            _cachedPartialChild != null) {
          child = _cachedPartialChild!;
        } else {
          _cachedPartialChild = widget.childBuilder(visibleText);
          _cachedPartialChildText = visibleText;
          child = _cachedPartialChild!;
        }
        final tailProgress = _revealStops.isEmpty
            ? 1.0
            : (stopIndex / _revealStops.length).clamp(0.0, 1.0);
        final easedTailProgress = Curves.easeOutCubic.transform(tailProgress);
        // Skip the GPU blur under reduceMotion (raster cost); fade/slide remain.
        final blur = widget.reduceMotion ? 0.0 : (1 - easedTailProgress) * 1.35;
        final revealedChild = blur <= 0.01
            ? child
            : ImageFiltered(
                imageFilter: ui.ImageFilter.blur(sigmaX: blur, sigmaY: blur),
                child: child,
              );
        final animatedChild = Transform.translate(
          offset: Offset(0, (1 - easedTailProgress) * 2.0),
          child: Opacity(
            opacity: (0.58 + easedTailProgress * 0.42).clamp(0.0, 1.0),
            child: revealedChild,
          ),
        );
        if (visibleEnd >= widget.text.length) {
          return animatedChild;
        }
        return Stack(
          clipBehavior: Clip.none,
          children: [
            animatedChild,
            Positioned.fill(
              child: IgnorePointer(
                child: Opacity(
                  opacity: 0,
                  child: Text(widget.text),
                ),
              ),
            ),
          ],
        );
      },
    );
  }
}

class _SmoothWordRevealText extends StatefulWidget {
  const _SmoothWordRevealText(
    this.text, {
    super.key,
    required this.revealKey,
    this.style,
    this.softWrap,
  });

  final String text;
  final Object revealKey;
  final TextStyle? style;
  final bool? softWrap;

  @override
  State<_SmoothWordRevealText> createState() => _SmoothWordRevealTextState();
}

class _SmoothWordRevealTextState extends State<_SmoothWordRevealText>
    with SingleTickerProviderStateMixin {
  late final AnimationController _controller;
  List<int> _revealStops = const <int>[];
  var _previousText = '';
  var _stablePrefixEnd = 0;

  @override
  void initState() {
    super.initState();
    _controller = AnimationController(vsync: this);
    _previousText = widget.text;
    _configureReveal(
      from: 0,
      animate: !_assistantRevealWasRemembered('word', widget.revealKey),
    );
    _controller.addStatusListener(_rememberCompletedReveal);
  }

  @override
  void didUpdateWidget(covariant _SmoothWordRevealText oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (widget.text == oldWidget.text &&
        widget.revealKey == oldWidget.revealKey) {
      return;
    }
    final sameReveal = widget.revealKey == oldWidget.revealKey;
    final prefix =
        sameReveal ? _commonPrefixLength(oldWidget.text, widget.text) : 0;
    _previousText = widget.text;
    _configureReveal(
      from: prefix,
      animate: sameReveal ||
          !_assistantRevealWasRemembered('word', widget.revealKey),
    );
  }

  void _rememberCompletedReveal(AnimationStatus status) {
    if (status == AnimationStatus.completed) {
      _rememberAssistantReveal('word', widget.revealKey);
    }
  }

  void _configureReveal({required int from, required bool animate}) {
    _stablePrefixEnd = from.clamp(0, widget.text.length);
    _revealStops = _wordRevealStops(widget.text, _stablePrefixEnd);
    if (_revealStops.isEmpty && _stablePrefixEnd < widget.text.length) {
      _revealStops = <int>[widget.text.length];
    }
    if (!animate || _revealStops.isEmpty) {
      _controller.stop();
      _controller.value = 1;
      return;
    }
    _controller
      ..duration = _wordRevealDuration(_revealStops.length)
      ..reset()
      ..forward();
  }

  @override
  void dispose() {
    _controller.removeStatusListener(_rememberCompletedReveal);
    if (_controller.value >= 1) {
      _rememberAssistantReveal('word', widget.revealKey);
    }
    _controller.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    if (_revealStops.isEmpty || _previousText != widget.text) {
      return Text(
        widget.text,
        style: widget.style,
        softWrap: widget.softWrap,
      );
    }
    return AnimatedSize(
      duration: const Duration(milliseconds: 140),
      curve: Curves.easeOutCubic,
      alignment: Alignment.topLeft,
      child: AnimatedBuilder(
        animation: _controller,
        builder: (context, _) {
          final rawValue = _controller.value.clamp(0.0, 1.0);
          final eased = Curves.easeOutCubic.transform(rawValue);
          final stopIndex = (eased * _revealStops.length)
              .ceil()
              .clamp(0, _revealStops.length);
          final visibleEnd = stopIndex <= 0
              ? _stablePrefixEnd
              : _revealStops[stopIndex - 1].clamp(0, widget.text.length);
          final tailProgress = _revealStops.isEmpty
              ? 1.0
              : (stopIndex / _revealStops.length).clamp(0.0, 1.0);
          final easedTailProgress = Curves.easeOutCubic.transform(tailProgress);
          final visibleText = widget.text.substring(0, visibleEnd);
          final visibleChild = Text(
            visibleText,
            style: widget.style,
            softWrap: widget.softWrap,
          );
          final animatedVisibleChild = Transform.translate(
            offset: Offset(0, (1 - easedTailProgress) * 2.5),
            child: Opacity(
              opacity: ui.lerpDouble(0.72, 1, easedTailProgress) ?? 1,
              child: visibleChild,
            ),
          );
          if (visibleEnd >= widget.text.length) {
            return animatedVisibleChild;
          }
          return Stack(
            clipBehavior: Clip.none,
            children: [
              animatedVisibleChild,
              Positioned.fill(
                child: IgnorePointer(
                  child: Opacity(
                    opacity: 0,
                    child: Text(
                      widget.text,
                      style: widget.style,
                      softWrap: widget.softWrap,
                    ),
                  ),
                ),
              ),
            ],
          );
        },
      ),
    );
  }
}

List<int> _wordRevealStops(String text, int start) {
  final safeStart = start.clamp(0, text.length);
  final tail = text.substring(safeStart);
  if (tail.isEmpty) {
    return const <int>[];
  }
  final stops = <int>[];
  for (final match in RegExp(r'\S+\s*').allMatches(tail)) {
    stops.add(safeStart + match.end);
  }
  if (stops.isEmpty || stops.last != text.length) {
    stops.add(text.length);
  }
  return stops;
}

Duration _wordRevealDuration(int wordCount) {
  if (wordCount <= 0) {
    return const Duration(milliseconds: 120);
  }
  final millis = (wordCount * 34).clamp(180, 1600).toInt();
  return Duration(milliseconds: millis);
}

class _StreamingRevealSection extends StatefulWidget {
  const _StreamingRevealSection({
    required this.child,
    required this.delay,
  });

  final Widget child;
  final Duration delay;

  @override
  State<_StreamingRevealSection> createState() =>
      _StreamingRevealSectionState();
}

class _StreamingRevealSectionState extends State<_StreamingRevealSection>
    with SingleTickerProviderStateMixin {
  late final AnimationController _controller;
  Timer? _delayTimer;

  @override
  void initState() {
    super.initState();
    _controller = AnimationController(
      vsync: this,
      duration: const Duration(milliseconds: 300),
    );
    if (widget.delay == Duration.zero) {
      _controller.forward();
    } else {
      _delayTimer = Timer(widget.delay, () {
        if (mounted) {
          _controller.forward();
        }
      });
    }
  }

  @override
  void dispose() {
    _delayTimer?.cancel();
    _controller.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    return AnimatedBuilder(
      animation: _controller,
      builder: (context, child) {
        final value = Curves.easeOutCubic.transform(_controller.value);
        final blur = (1 - value) * 2.2;
        return Transform.translate(
          offset: Offset(0, (1 - value) * 8),
          child: Opacity(
            opacity: value.clamp(0.0, 1.0),
            child: ImageFiltered(
              imageFilter: ui.ImageFilter.blur(sigmaX: blur, sigmaY: blur),
              child: child,
            ),
          ),
        );
      },
      child: widget.child,
    );
  }
}

/// 🚀 Performance: Incremental markdown sectioning
/// Instead of returning the entire text as one section (which forces full
/// markdown re-parse on every update), we split by line boundaries.
/// Previously completed lines become separate sections that only get the
/// new tail text re-parsed each frame.
List<String> _streamingTextSections(String text) {
  if (text.isEmpty) {
    return const [];
  }
  // 🚀 Split by newlines so only the tail (new text) needs re-parsing
  // Previously rendered lines are separate sections with stable keys
  final lines = text.split('\n');
  // Group lines into sections of max 30 lines to keep sections manageable
  final sections = <String>[];
  var currentSection = <String>[];
  for (var i = 0; i < lines.length; i++) {
    currentSection.add(lines[i]);
    if (currentSection.length >= 30 || i == lines.length - 1) {
      sections.add(currentSection.join('\n'));
      currentSection = [];
    }
  }
  return sections.isEmpty ? [text] : sections;
}

int _streamingSectionStart(List<String> sections, int sectionIndex) {
  var start = 0;
  for (var index = 0; index < sectionIndex; index++) {
    start += sections[index].length;
  }
  return start;
}

int _commonPrefixLength(String previous, String next) {
  final limit = math.min(previous.length, next.length);
  var index = 0;
  while (
      index < limit && previous.codeUnitAt(index) == next.codeUnitAt(index)) {
    index++;
  }
  return index;
}
