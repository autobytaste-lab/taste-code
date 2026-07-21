// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of '../../tastecode_ui.dart';

class _CompletedHistoryWorkedCard extends StatefulWidget {
  const _CompletedHistoryWorkedCard({
    required this.turn,
    required this.onAnswerAsk,
    required this.onStopTurn,
    required this.workspacePath,
    required this.runtimeBaseUrl,
    required this.onShowArtifactInReview,
    required this.onOpenBrowserTarget,
    required this.onOpenArtifact,
  });

  final CompletedHistoryTurn turn;
  final Future<void> Function(RuntimeAsk ask, String answer) onAnswerAsk;
  final VoidCallback onStopTurn;
  final String workspacePath;
  final String runtimeBaseUrl;
  final ValueChanged<String> onShowArtifactInReview;
  final ValueChanged<String> onOpenBrowserTarget;
  final Future<void> Function(String path, ArtifactOpenAction action)
      onOpenArtifact;

  @override
  State<_CompletedHistoryWorkedCard> createState() =>
      _CompletedHistoryWorkedCardState();
}

class _CompletedHistoryWorkedCardState
    extends State<_CompletedHistoryWorkedCard> {
  bool _expanded = false;

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;
    final items = widget.turn.workedItems;
    final transcriptElements = _completedHistoryWorkedTranscriptElements(
      widget.turn.workedMessages,
    );
    final hasTranscript = _hasRenderableWorkTranscript(transcriptElements);
    final hasDetails = hasTranscript || items.isNotEmpty;
    return Padding(
      padding: const EdgeInsets.symmetric(vertical: 6),
      child: Align(
        alignment: Alignment.centerLeft,
        child: ConstrainedBox(
          constraints: const BoxConstraints(maxWidth: 640),
          child: AnimatedContainer(
            duration: const Duration(milliseconds: 160),
            curve: Curves.easeOutCubic,
            decoration: BoxDecoration(
              color: palette.elevatedPanel.withValues(
                alpha: palette.darkPanels ? 0.30 : 0.48,
              ),
              borderRadius: BorderRadius.circular(10),
            ),
            child: Column(
              mainAxisSize: MainAxisSize.min,
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                InkWell(
                  borderRadius: BorderRadius.circular(10),
                  onTap: !hasDetails
                      ? null
                      : () => setState(() => _expanded = !_expanded),
                  child: Padding(
                    padding: const EdgeInsets.symmetric(
                      horizontal: 10,
                      vertical: 7,
                    ),
                    child: Row(
                      children: [
                        if (hasDetails) ...[
                          Icon(
                            _expanded
                                ? Icons.keyboard_arrow_down_rounded
                                : Icons.keyboard_arrow_right_rounded,
                            size: 15,
                            color: palette.muted,
                          ),
                          const SizedBox(width: 4),
                        ],
                        Icon(
                          Icons.task_alt_rounded,
                          size: 13,
                          color: items.isEmpty ? palette.muted : tcGreen,
                        ),
                        const SizedBox(width: 7),
                        Expanded(
                          child: Text(
                            widget.turn.counts.label,
                            maxLines: 1,
                            overflow: TextOverflow.ellipsis,
                            style: TextStyle(
                              color: palette.text,
                              fontWeight: tcAppFontWeight,
                              fontSize: responsiveToolCallFontSize(context),
                            ),
                          ),
                        ),
                      ],
                    ),
                  ),
                ),
                if (!_expanded && items.isNotEmpty)
                  Padding(
                    padding: const EdgeInsets.fromLTRB(31, 0, 10, 8),
                    child: Text(
                      _completedHistoryWorkedPreview(items),
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: TextStyle(
                        color: palette.muted,
                        fontSize: responsiveToolCallFontSize(context) - 1,
                        height: 1.2,
                      ),
                    ),
                  ),
                AnimatedSize(
                  duration: const Duration(milliseconds: 160),
                  curve: Curves.easeOutCubic,
                  alignment: Alignment.topLeft,
                  child: !_expanded
                      ? const SizedBox.shrink()
                      : Padding(
                          padding: const EdgeInsets.fromLTRB(10, 0, 10, 10),
                          child: hasTranscript
                              ? _CompletedHistoryWorkedTranscript(
                                  elements: transcriptElements,
                                  items: items,
                                  onAnswerAsk: widget.onAnswerAsk,
                                  onStopTurn: widget.onStopTurn,
                                  workspacePath: widget.workspacePath,
                                  runtimeBaseUrl: widget.runtimeBaseUrl,
                                  onShowArtifactInReview:
                                      widget.onShowArtifactInReview,
                                  onOpenBrowserTarget:
                                      widget.onOpenBrowserTarget,
                                  onOpenArtifact: widget.onOpenArtifact,
                                )
                              : _CompletedHistoryWorkedTimeline(items: items),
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

class _CompletedHistoryWorkedTranscript extends StatelessWidget {
  const _CompletedHistoryWorkedTranscript({
    required this.elements,
    required this.items,
    required this.onAnswerAsk,
    required this.onStopTurn,
    required this.workspacePath,
    required this.runtimeBaseUrl,
    required this.onShowArtifactInReview,
    required this.onOpenBrowserTarget,
    required this.onOpenArtifact,
  });

  final List<ConversationElement> elements;
  final List<CompletedHistoryWorkedItem> items;
  final Future<void> Function(RuntimeAsk ask, String answer) onAnswerAsk;
  final VoidCallback onStopTurn;
  final String workspacePath;
  final String runtimeBaseUrl;
  final ValueChanged<String> onShowArtifactInReview;
  final ValueChanged<String> onOpenBrowserTarget;
  final Future<void> Function(String path, ArtifactOpenAction action)
      onOpenArtifact;

  @override
  Widget build(BuildContext context) {
    final transcriptWidgets = _buildConversationElementWidgets(
      elements,
      messageRevealKey:
          Object.hash('completed-history-worked', elements.length),
      onAnswerAsk: onAnswerAsk,
      onStopTurn: onStopTurn,
      selectableText: true,
      workspacePath: workspacePath,
      runtimeBaseUrl: runtimeBaseUrl,
      onShowArtifactInReview: onShowArtifactInReview,
      onOpenBrowserTarget: onOpenBrowserTarget,
      onOpenArtifact: onOpenArtifact,
      isLatestAssistant: false,
      renderReasoningBlocks: true,
      showAssistantTextInTurnSummary: false,
      allowExpandedToolDetails: false,
      expandToolActivityDetails: false,
      showCollapsedRowWhenExpanded: true,
      compactAssistantText: true,
    );
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      mainAxisSize: MainAxisSize.min,
      children: [
        ...transcriptWidgets,
        if (transcriptWidgets.isEmpty &&
            items.any((item) => item.detail.trim().isNotEmpty)) ...[
          _CompletedHistoryWorkedTimeline(items: items),
        ],
      ],
    );
  }
}

List<ConversationElement> _completedHistoryWorkedTranscriptElements(
  List<ChatMessage> workedMessages,
) {
  final elements = <ConversationElement>[];
  final seen = <String>{};

  void addIfNew(ConversationElement element) {
    final key = _completedHistoryWorkedElementDedupeKey(element);
    if (key.isEmpty || seen.add(key)) {
      elements.add(element);
    }
  }

  for (final message in workedMessages) {
    final segments = CompletedConversationTurnSegments.fromElements(
      message.displayElements,
      finalText: message.text,
    );
    for (final element in segments.workTranscriptElements) {
      addIfNew(element);
    }

    for (final tool in message.tools.values) {
      addIfNew(ConversationElement.tool(tool));
    }
  }
  return List.unmodifiable(elements);
}

String _completedHistoryWorkedElementDedupeKey(ConversationElement element) {
  switch (element.kind) {
    case ConversationElementKind.steerPrompt:
      return '';
    case ConversationElementKind.text:
    case ConversationElementKind.reasoning:
      final text = element.text.trim();
      return text.isEmpty ? '' : '${element.kind.name}:$text';
    case ConversationElementKind.tool:
      final tool = element.tool;
      if (tool == null) {
        return '';
      }
      final id = tool.id.trim();
      if (id.isNotEmpty) {
        return 'tool:id:$id';
      }
      return 'tool:fallback:${tool.name.trim()}\n${tool.input.trim()}\n${tool.output.trim()}';
    case ConversationElementKind.ask:
      final ask = element.ask;
      if (ask == null) {
        return '';
      }
      final id = ask.id.trim();
      return id.isEmpty ? 'ask:${ask.question.trim()}' : 'ask:id:$id';
  }
}

String _completedHistoryWorkedPreview(
  List<CompletedHistoryWorkedItem> items,
) {
  final labels = <String>[];
  for (final item in items) {
    final title = item.title.trim();
    if (title.isEmpty || labels.contains(title)) {
      continue;
    }
    labels.add(title);
    if (labels.length >= 3) {
      break;
    }
  }
  if (labels.isEmpty) {
    return 'Expand to view work';
  }
  final extra = items.length - labels.length;
  return extra > 0
      ? '${labels.join(' • ')} • +$extra more'
      : labels.join(' • ');
}

class _CompletedHistoryWorkedTimeline extends StatelessWidget {
  const _CompletedHistoryWorkedTimeline({required this.items});

  final List<CompletedHistoryWorkedItem> items;

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;
    return Column(
      children: [
        for (var index = 0; index < items.length; index++)
          _CompletedHistoryWorkedTimelineRow(
            item: items[index],
            last: index == items.length - 1,
            mutedColor: palette.muted,
          ),
      ],
    );
  }
}

class _CompletedHistoryWorkedTimelineRow extends StatelessWidget {
  const _CompletedHistoryWorkedTimelineRow({
    required this.item,
    required this.last,
    required this.mutedColor,
  });

  final CompletedHistoryWorkedItem item;
  final bool last;
  final Color mutedColor;

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;
    final color = _completedHistoryWorkedItemColor(item.kind);
    return Padding(
      padding: EdgeInsets.only(bottom: last ? 0 : 9),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Padding(
            padding: const EdgeInsets.only(top: 2),
            child: Icon(
              _completedHistoryWorkedItemIcon(item.kind),
              size: 15,
              color: color,
            ),
          ),
          const SizedBox(width: 8),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  item.title,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(
                    color: palette.text,
                    fontWeight: tcAppFontWeight,
                    fontSize: 12.5,
                  ),
                ),
                if (item.detail.trim().isNotEmpty) ...[
                  const SizedBox(height: 2),
                  Text(
                    item.detail.trim(),
                    maxLines: 4,
                    overflow: TextOverflow.ellipsis,
                    style: TextStyle(
                      color: mutedColor,
                      fontSize: 11.5,
                      height: 1.25,
                    ),
                  ),
                ],
              ],
            ),
          ),
        ],
      ),
    );
  }
}

IconData _completedHistoryWorkedItemIcon(CompletedHistoryWorkedItemKind kind) {
  switch (kind) {
    case CompletedHistoryWorkedItemKind.tool:
      return Icons.build_rounded;
    case CompletedHistoryWorkedItemKind.agent:
      return Icons.smart_toy_rounded;
    case CompletedHistoryWorkedItemKind.testRun:
      return Icons.science_rounded;
    case CompletedHistoryWorkedItemKind.status:
      return Icons.info_outline_rounded;
    case CompletedHistoryWorkedItemKind.summary:
      return Icons.summarize_rounded;
    case CompletedHistoryWorkedItemKind.other:
      return Icons.circle_rounded;
  }
}

Color _completedHistoryWorkedItemColor(CompletedHistoryWorkedItemKind kind) {
  switch (kind) {
    case CompletedHistoryWorkedItemKind.testRun:
      return tcBlue;
    case CompletedHistoryWorkedItemKind.agent:
      return tcBlue;
    case CompletedHistoryWorkedItemKind.summary:
      return tcGreen;
    case CompletedHistoryWorkedItemKind.status:
      return tcYellow;
    case CompletedHistoryWorkedItemKind.tool:
    case CompletedHistoryWorkedItemKind.other:
      return tcMuted;
  }
}
