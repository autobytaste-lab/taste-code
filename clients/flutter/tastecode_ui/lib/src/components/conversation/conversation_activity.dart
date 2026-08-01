// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Extracted from conversation.dart to keep conversation UI maintainable.
part of '../../tastecode_ui.dart';

class TurnChangeSummaryControls {
  const TurnChangeSummaryControls({
    required this.reverted,
    required this.busy,
    required this.error,
    required this.onPressed,
  });

  final bool reverted;
  final bool busy;
  final String error;
  final VoidCallback onPressed;

  String get tooltip =>
      reverted ? 'Reapply latest turn changes' : 'Undo latest turn changes';

  IconData get icon => reverted ? Icons.redo : Icons.undo;
}

class _TurnChangeSummaryButton extends StatelessWidget {
  const _TurnChangeSummaryButton({required this.controls});

  final TurnChangeSummaryControls controls;

  @override
  Widget build(BuildContext context) {
    return Tooltip(
      message: controls.busy ? 'Applying latest turn patch' : controls.tooltip,
      child: InkWell(
        borderRadius: BorderRadius.circular(8),
        onTap: controls.busy ? null : controls.onPressed,
        child: SizedBox(
          width: 22,
          height: 22,
          child: Center(
            child: controls.busy
                ? SizedBox(
                    width: 10,
                    height: 10,
                    child: CircularProgressIndicator(
                      strokeWidth: 1.3,
                      color: context.tcPalette.text,
                    ),
                  )
                : Icon(controls.icon, size: 12, color: context.tcPalette.text),
          ),
        ),
      ),
    );
  }
}

@visibleForTesting
const compactSummaryRevealSettleDuration = Duration(milliseconds: 260);

@visibleForTesting
class CompactSummaryBlurryReveal extends StatefulWidget {
  const CompactSummaryBlurryReveal({
    super.key,
    required this.child,
    required this.revealKey,
  });

  final Widget child;
  final Object revealKey;

  @override
  State<CompactSummaryBlurryReveal> createState() =>
      _CompactSummaryBlurryRevealState();
}

class _CompactSummaryBlurryRevealState extends State<CompactSummaryBlurryReveal>
    with SingleTickerProviderStateMixin {
  late final AnimationController _controller;

  @override
  void initState() {
    super.initState();
    _controller = AnimationController(
      vsync: this,
      duration: compactSummaryRevealSettleDuration,
    )..forward();
  }

  @override
  void didUpdateWidget(covariant CompactSummaryBlurryReveal oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (widget.revealKey != oldWidget.revealKey) {
      _controller
        ..reset()
        ..forward();
    }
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
        final value = Curves.easeOutCubic.transform(
          _controller.value.clamp(0.0, 1.0),
        );
        final blur = (1 - value) * 2.2;
        final opacity = ui.lerpDouble(0.62, 1, value) ?? 1;
        final revealedChild = blur <= 0.01
            ? child
            : ImageFiltered(
                imageFilter: ui.ImageFilter.blur(sigmaX: blur, sigmaY: blur),
                child: child,
              );
        return Opacity(
          opacity: opacity.clamp(0.0, 1.0),
          child: revealedChild,
        );
      },
      child: widget.child,
    );
  }
}

class _TurnSummaryFileRow extends StatelessWidget {
  const _TurnSummaryFileRow({
    required this.file,
    required this.workspacePath,
    required this.onShowFileInReview,
    required this.onOpenBrowserTarget,
    required this.onOpenArtifact,
  });

  final DiffFileSummary file;
  final String workspacePath;
  final ValueChanged<String> onShowFileInReview;
  final ValueChanged<String> onOpenBrowserTarget;
  final Future<void> Function(String path, ArtifactOpenAction action)
      onOpenArtifact;

  @override
  Widget build(BuildContext context) {
    final link = ArtifactFileLink.fromPath(file.path, workspacePath);
    final isVideo = _artifactLinkIsVideo(link);
    if (isVideo) {
      return _TurnSummaryVideoFileRow(
        file: file,
        link: link,
        onOpenArtifact: onOpenArtifact,
      );
    }
    return Row(
      children: [
        Expanded(
          child: _InlineArtifactFileLink(
            link: link,
            onShowArtifactInReview: onShowFileInReview,
            onOpenBrowserTarget: onOpenBrowserTarget,
            onOpenArtifact: onOpenArtifact,
            color: context.tcPalette.text,
          ),
        ),
        const SizedBox(width: 8),
        Text(
          '+${file.added}',
          style: const TextStyle(
            color: tcGreen,
            fontSize: 12,
            fontWeight: tcAppFontWeight,
          ),
        ),
        const SizedBox(width: 6),
        Text(
          '-${file.removed}',
          style: const TextStyle(
            color: tcRed,
            fontSize: 12,
            fontWeight: tcAppFontWeight,
          ),
        ),
      ],
    );
  }
}

bool _artifactLinkIsVideo(ArtifactFileLink link) {
  return isVideoAttachmentPath(link.absolutePath) ||
      isVideoAttachmentPath(link.reviewPath) ||
      isVideoAttachmentPath(link.displayPath);
}

class _TurnSummaryVideoFileRow extends StatelessWidget {
  const _TurnSummaryVideoFileRow({
    required this.file,
    required this.link,
    required this.onOpenArtifact,
  });

  final DiffFileSummary file;
  final ArtifactFileLink link;
  final Future<void> Function(String path, ArtifactOpenAction action)
      onOpenArtifact;

  @override
  Widget build(BuildContext context) {
    return InkWell(
      key: const ValueKey('turn-summary-video-file-row'),
      borderRadius: BorderRadius.circular(8),
      onTap: () =>
          onOpenArtifact(link.reviewPath, ArtifactOpenAction.externalBrowser),
      onSecondaryTapDown: (details) => showArtifactLinkMenu(
        context,
        details.globalPosition,
        link,
        onOpenArtifact,
      ),
      child: Padding(
        padding: const EdgeInsets.symmetric(horizontal: 2, vertical: 3),
        child: Row(
          children: [
            Container(
              width: 28,
              height: 24,
              decoration: BoxDecoration(
                color: context.tcPalette.selectedFill,
                borderRadius: BorderRadius.circular(7),
                border: Border.all(color: context.tcPalette.selectedBorder),
              ),
              child: Icon(
                Icons.play_arrow_rounded,
                size: 18,
                color: context.tcPalette.text,
              ),
            ),
            const SizedBox(width: 8),
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(
                    link.displayPath,
                    key: const ValueKey('turn-summary-video-file-path'),
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: TextStyle(
                      color: context.tcPalette.text,
                      fontSize: 12,
                      fontWeight: tcAppFontWeight,
                    ),
                  ),
                  const SizedBox(height: 1),
                  Text(
                    'Tap to play video',
                    key: const ValueKey('turn-summary-video-play-label'),
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: TextStyle(
                      color: context.tcPalette.muted,
                      fontSize: responsiveToolCallFontSize(context) - 1,
                    ),
                  ),
                ],
              ),
            ),
            const SizedBox(width: 8),
            if (file.added > 0 || file.removed > 0) ...[
              Text(
                '+${file.added}',
                style: const TextStyle(
                  color: tcGreen,
                  fontSize: 12,
                  fontWeight: tcAppFontWeight,
                ),
              ),
              const SizedBox(width: 6),
              Text(
                '-${file.removed}',
                style: const TextStyle(
                  color: tcRed,
                  fontSize: 12,
                  fontWeight: tcAppFontWeight,
                ),
              ),
            ],
          ],
        ),
      ),
    );
  }
}

@visibleForTesting
class TurnActivitySummaryTestHarness extends StatelessWidget {
  const TurnActivitySummaryTestHarness({
    super.key,
    required this.display,
    this.assistantText = '',
    this.assistantPreviewText = '',
    this.workspacePath = '',
    this.runtimeBaseUrl = '',
    this.allowExpandedDetails = true,
    this.initiallyExpanded = false,
    this.onOpenBrowserTarget,
    this.onOpenArtifact,
    this.onShowFileInReview,
  });

  final TurnActivitySummaryDisplay display;
  final String assistantText;
  final String assistantPreviewText;
  final bool allowExpandedDetails;
  final bool initiallyExpanded;
  final String workspacePath;
  final String runtimeBaseUrl;
  final ValueChanged<String>? onOpenBrowserTarget;
  final ValueChanged<String>? onShowFileInReview;
  final Future<void> Function(String path, ArtifactOpenAction action)?
      onOpenArtifact;

  @override
  Widget build(BuildContext context) {
    return _TurnActivitySummary(
      display: display,
      assistantText: assistantText,
      assistantPreviewText: assistantPreviewText,
      allowExpandedDetails: allowExpandedDetails,
      initiallyExpanded: initiallyExpanded,
      workspacePath: workspacePath,
      runtimeBaseUrl: runtimeBaseUrl,
      onShowArtifactInReview: (_) {},
      onShowFileInReview: onShowFileInReview ?? (_) {},
      onOpenBrowserTarget: onOpenBrowserTarget ?? (_) {},
      onOpenArtifact: onOpenArtifact ?? (_, __) async {},
    );
  }
}

class _TurnActivitySummary extends StatefulWidget {
  const _TurnActivitySummary({
    required this.display,
    this.turnChangeControls,
    this.assistantText = '',
    this.assistantPreviewText = '',
    this.allowExpandedDetails = true,
    this.initiallyExpanded = false,
    this.revealSummary = true,
    this.completedWorkDuration,
    this.completedWorkTranscriptElements = const <ConversationElement>[],
    required this.workspacePath,
    required this.runtimeBaseUrl,
    required this.onShowArtifactInReview,
    required this.onShowFileInReview,
    required this.onOpenBrowserTarget,
    required this.onOpenArtifact,
  });

  final TurnActivitySummaryDisplay display;
  final TurnChangeSummaryControls? turnChangeControls;
  final String assistantText;
  final String assistantPreviewText;
  final bool allowExpandedDetails;
  final bool initiallyExpanded;
  final bool revealSummary;
  final Duration? completedWorkDuration;
  final List<ConversationElement> completedWorkTranscriptElements;
  final String workspacePath;
  final String runtimeBaseUrl;
  final ValueChanged<String> onShowArtifactInReview;
  final ValueChanged<String> onShowFileInReview;
  final ValueChanged<String> onOpenBrowserTarget;
  final Future<void> Function(String path, ArtifactOpenAction action)
      onOpenArtifact;

  @override
  State<_TurnActivitySummary> createState() => _TurnActivitySummaryState();
}

class _TurnActivitySummaryState extends State<_TurnActivitySummary> {
  late bool _expanded = widget.initiallyExpanded;
  late bool _showAllChangedFiles = widget.initiallyExpanded;

  @override
  Widget build(BuildContext context) {
    final display = widget.display;
    if (!display.hasActivity) {
      return const SizedBox.shrink();
    }
    final running = display.status == TurnActivityStatus.running;
    final toolLoopActive = display.activeToolLoop || running;
    final failed = display.status == TurnActivityStatus.failed;
    final success = display.status == TurnActivityStatus.success;
    final latestTool = display.tools.isEmpty ? null : display.tools.last.tool;
    final palette = context.tcPalette;
    final neutralToolDisplay = palette.brightness == Brightness.light;
    final statusColor = neutralToolDisplay
        ? palette.toolDoneText
        : failed
            ? palette.toolDoneText
            : running
                ? tcToolRunningText
                : success
                    ? tcGreen
                    : tcMuted;
    final titleColor = neutralToolDisplay
        ? (running ? palette.toolRunningText : palette.toolDoneText)
        : failed
            ? (running ? palette.toolRunningText : palette.toolDoneText)
            : running
                ? tcToolRunningText
                : success
                    ? tcToolDoneText
                    : tcMuted;
    final hasExpandedDetails = widget.allowExpandedDetails &&
        (display.tools.isNotEmpty || display.changedFiles.isNotEmpty);
    final collapsedLabel = _statuslessTurnActivityLabel(display.collapsedLabel);
    final controls = widget.turnChangeControls;
    final completedWorkDuration = widget.completedWorkDuration;
    final completedWorkMode = completedWorkDuration != null;
    final completedWorkTranscriptElements =
        widget.completedWorkTranscriptElements;
    final effectiveHasExpandedDetails = completedWorkMode
        ? _hasRenderableWorkTranscript(completedWorkTranscriptElements)
        : hasExpandedDetails;
    final completedWorkToolCount = display.tools.length;
    final completedWorkToolCountLabel = completedWorkToolCount <= 0
        ? ''
        : ' · $completedWorkToolCount ${completedWorkToolCount == 1 ? 'tool' : 'tools'}';
    final effectiveCollapsedLabel = completedWorkMode
        ? 'Worked for ${_formatWorkedForDuration(completedWorkDuration)}'
            '$completedWorkToolCountLabel'
        : collapsedLabel;
    final assistantPreview =
        completedWorkMode ? '' : widget.assistantPreviewText.trim();
    final expandedChangedFiles =
        _expandedChangedFilesForDisplay(display, widget.workspacePath);
    final changedFiles = expandedChangedFiles.take(8).toList();
    final extraFiles = expandedChangedFiles.length - changedFiles.length;
    final imageRefs = _toolImageAssetRefs(
      display.tools.map((toolDisplay) => toolDisplay.tool),
      workspacePath: widget.workspacePath,
    );
    final summaryRevealKey = Object.hash(
      effectiveCollapsedLabel,
      display.status,
      latestTool?.id,
      display.changedFiles.length,
    );
    final useChangedFileCard = !completedWorkMode &&
        !running &&
        display.tools.isEmpty &&
        expandedChangedFiles.isNotEmpty;
    if (useChangedFileCard) {
      final card = _TurnChangeFileCard(
        files: expandedChangedFiles,
        added: display.added,
        removed: display.removed,
        showAllFiles: _showAllChangedFiles,
        turnChangeControls: controls,
        workspacePath: widget.workspacePath,
        onToggleShowAllFiles: () {
          setState(() {
            _showAllChangedFiles = !_showAllChangedFiles;
          });
        },
        onShowArtifactInReview: widget.onShowArtifactInReview,
        onShowFileInReview: widget.onShowFileInReview,
        onOpenArtifact: widget.onOpenArtifact,
      );
      final revealedCard = widget.revealSummary
          ? CompactSummaryBlurryReveal(
              revealKey: summaryRevealKey,
              child: card,
            )
          : card;
      return Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          revealedCard,
          if ((controls?.error.trim().isNotEmpty ?? false)) ...[
            const SizedBox(height: 6),
            Text(
              controls!.error,
              maxLines: 2,
              overflow: TextOverflow.ellipsis,
              style: TextStyle(
                color: context.tcPalette.muted,
                fontSize: 12,
                height: 1.25,
              ),
            ),
          ],
        ],
      );
    }
    final summaryRow = Row(
      key: const ValueKey('turn-activity-summary-row'),
      children: [
        if (effectiveHasExpandedDetails && _expanded) ...[
          Icon(
            Icons.keyboard_arrow_down,
            size: 12,
            color: context.tcPalette.muted,
          ),
          const SizedBox(width: 4),
        ],
        Icon(
          latestTool == null
              ? Icons.difference_outlined
              : toolIcon(latestTool.name, latestTool.input),
          size: 12,
          color: titleColor,
        ),
        const SizedBox(width: 6),
        Expanded(
          child: toolLoopActive
              ? _RunningToolRevealText(
                  effectiveCollapsedLabel,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  trailing: _AnimatedDots(color: titleColor),
                  style: TextStyle(
                    fontSize: responsiveToolCallFontSize(context),
                    fontWeight: tcAppFontWeight,
                    letterSpacing: 0,
                  ),
                )
              : _TurnActivityCollapsedLabelText(
                  label: effectiveCollapsedLabel,
                  added: completedWorkMode ? 0 : display.added,
                  removed: completedWorkMode ? 0 : display.removed,
                  color: titleColor,
                ),
        ),
        if (controls != null) ...[
          const SizedBox(width: 6),
          _TurnChangeSummaryButton(controls: controls),
        ] else if (!running && latestTool == null) ...[
          const SizedBox(width: 8),
          Icon(
            success ? Icons.check_rounded : Icons.circle,
            size: success ? 11 : 5,
            color: statusColor,
          ),
        ],
      ],
    );
    return InkWell(
      key: const ValueKey('turn-activity-summary'),
      onTap: !effectiveHasExpandedDetails
          ? null
          : () {
              setState(() {
                _expanded = !_expanded;
              });
            },
      child: AnimatedContainer(
        duration: const Duration(milliseconds: 180),
        curve: Curves.easeOutCubic,
        width: double.infinity,
        padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 1),
        decoration: BoxDecoration(
          color: Colors.transparent,
          borderRadius: BorderRadius.circular(5),
        ),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            if (toolLoopActive || !widget.revealSummary)
              summaryRow
            else
              CompactSummaryBlurryReveal(
                revealKey: summaryRevealKey,
                child: summaryRow,
              ),
            if ((controls?.error.trim().isNotEmpty ?? false)) ...[
              const SizedBox(height: 6),
              Text(
                controls!.error,
                maxLines: 2,
                overflow: TextOverflow.ellipsis,
                style: TextStyle(
                  color: context.tcPalette.muted,
                  fontSize: 12,
                  height: 1.25,
                ),
              ),
            ],
            if (assistantPreview.isNotEmpty) ...[
              const SizedBox(height: 6),
              _TurnActivityAssistantMarkdownPreview(
                assistantPreview,
                key: const ValueKey('turn-activity-assistant-summary'),
                revealKey: Object.hash(
                  summaryRevealKey,
                  assistantPreview.length,
                ),
                workspacePath: widget.workspacePath,
                onShowArtifactInReview: widget.onShowArtifactInReview,
                onOpenBrowserTarget: widget.onOpenBrowserTarget,
                onOpenArtifact: widget.onOpenArtifact,
              ),
            ],
            if (!_expanded && imageRefs.isNotEmpty) ...[
              const SizedBox(height: 8),
              _ToolImageAssetsPreview(
                imageRefs: imageRefs.take(6).toList(growable: false),
                runtimeBaseUrl: widget.runtimeBaseUrl,
                compact: true,
                onOpenArtifact: widget.onOpenArtifact,
              ),
            ],
            if (effectiveHasExpandedDetails && _expanded) ...[
              const SizedBox(height: 8),
              if (completedWorkMode) ...[
                ..._buildConversationElementWidgets(
                  completedWorkTranscriptElements,
                  messageRevealKey: Object.hash(
                    'completed-work-transcript',
                    completedWorkTranscriptElements.length,
                    effectiveCollapsedLabel,
                  ),
                  onAnswerAsk: (_, __) async {},
                  onStopTurn: () {},
                  selectableText: true,
                  workspacePath: widget.workspacePath,
                  runtimeBaseUrl: widget.runtimeBaseUrl,
                  onShowArtifactInReview: widget.onShowArtifactInReview,
                  onShowFileInReview: widget.onShowFileInReview,
                  onOpenBrowserTarget: widget.onOpenBrowserTarget,
                  onOpenArtifact: widget.onOpenArtifact,
                  isLatestAssistant: false,
                  renderReasoningBlocks: true,
                  reasoningDuration: completedWorkDuration,
                  showAssistantTextInTurnSummary: false,
                  allowExpandedToolDetails: true,
                  expandToolActivityDetails: true,
                  showCollapsedRowWhenExpanded: false,
                  suppressTextInExpandedToolDetails: true,
                ),
              ] else ...[
                for (final toolDisplay in display.tools) ...[
                  KeyedSubtree(
                    key: ValueKey('tool-row-${toolDisplay.tool.id}'),
                    child: KeyedSubtree(
                      key: const ValueKey('tool-row'),
                      child: _ToolRow(
                        tool: toolDisplay.tool,
                        workspacePath: widget.workspacePath,
                        runtimeBaseUrl: widget.runtimeBaseUrl,
                        onShowArtifactInReview: widget.onShowArtifactInReview,
                        onOpenBrowserTarget: widget.onOpenBrowserTarget,
                        onOpenArtifact: widget.onOpenArtifact,
                      ),
                    ),
                  ),
                  const SizedBox(height: 4),
                ],
                if (changedFiles.isNotEmpty) ...[
                  const SizedBox(height: 2),
                  for (var index = 0; index < changedFiles.length; index++) ...[
                    _TurnSummaryFileRow(
                      file: changedFiles[index],
                      workspacePath: widget.workspacePath,
                      onShowFileInReview: widget.onShowFileInReview,
                      onOpenBrowserTarget: widget.onOpenBrowserTarget,
                      onOpenArtifact: widget.onOpenArtifact,
                    ),
                    if (index != changedFiles.length - 1)
                      const SizedBox(height: 6),
                  ],
                  if (extraFiles > 0) ...[
                    const SizedBox(height: 6),
                    Text(
                      '+$extraFiles more files',
                      style: TextStyle(
                        color: context.tcPalette.muted,
                        fontSize: responsiveToolCallFontSize(context),
                      ),
                    ),
                  ],
                ],
              ],
            ],
          ],
        ),
      ),
    );
  }
}

class _TurnActivityAssistantMarkdownPreview extends StatelessWidget {
  const _TurnActivityAssistantMarkdownPreview(
    this.text, {
    super.key,
    required this.revealKey,
    required this.workspacePath,
    required this.onShowArtifactInReview,
    required this.onOpenBrowserTarget,
    required this.onOpenArtifact,
  });

  final String text;
  final Object revealKey;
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
    final baseStyle = TextStyle(
      color: context.tcPalette.text,
      fontSize: responsiveToolCallFontSize(context),
      height: 1.35,
      fontWeight: tcAppFontWeight,
    );
    final markdownStyle = _assistantMarkdownStyleSheet(
      context,
      baseStyle,
    ).copyWith(
      p: baseStyle,
      pPadding: EdgeInsets.zero,
      h1: baseStyle.copyWith(fontWeight: context.tcPalette.strongFontWeight),
      h2: baseStyle.copyWith(fontWeight: context.tcPalette.strongFontWeight),
      h3: baseStyle.copyWith(fontWeight: context.tcPalette.strongFontWeight),
      h4: baseStyle.copyWith(fontWeight: context.tcPalette.strongFontWeight),
      h5: baseStyle.copyWith(fontWeight: context.tcPalette.strongFontWeight),
      h6: baseStyle.copyWith(
        color: context.tcPalette.muted,
        fontWeight: context.tcPalette.strongFontWeight,
      ),
      h1Padding: EdgeInsets.zero,
      h2Padding: EdgeInsets.zero,
      h3Padding: EdgeInsets.zero,
      h4Padding: EdgeInsets.zero,
      h5Padding: EdgeInsets.zero,
      h6Padding: EdgeInsets.zero,
      blockSpacing: 4,
      listIndent: 18,
      listBulletPadding: const EdgeInsets.only(right: 4),
      tableCellsPadding: const EdgeInsets.symmetric(horizontal: 6, vertical: 4),
      tableHeadCellsPadding:
          const EdgeInsets.symmetric(horizontal: 6, vertical: 4),
    );
    return CompactSummaryBlurryReveal(
      revealKey: revealKey,
      child: _AssistantMarkdownContent(
        text: trimmedText,
        selectable: false,
        baseStyle: baseStyle,
        styleSheet: markdownStyle,
        workspacePath: workspacePath,
        onShowArtifactInReview: onShowArtifactInReview,
        onOpenBrowserTarget: onOpenBrowserTarget,
        onOpenArtifact: onOpenArtifact,
      ),
    );
  }
}

class _TurnChangeFileCard extends StatelessWidget {
  const _TurnChangeFileCard({
    required this.files,
    required this.added,
    required this.removed,
    required this.showAllFiles,
    required this.turnChangeControls,
    required this.workspacePath,
    required this.onToggleShowAllFiles,
    required this.onShowArtifactInReview,
    required this.onShowFileInReview,
    required this.onOpenArtifact,
  });

  final List<DiffFileSummary> files;
  final int added;
  final int removed;
  final bool showAllFiles;
  final TurnChangeSummaryControls? turnChangeControls;
  final String workspacePath;
  final VoidCallback onToggleShowAllFiles;
  final ValueChanged<String> onShowArtifactInReview;
  final ValueChanged<String> onShowFileInReview;
  final Future<void> Function(String path, ArtifactOpenAction action)
      onOpenArtifact;

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;
    final previewCount = math.min(3, files.length);
    final visibleFiles =
        (showAllFiles ? files : files.take(previewCount)).toList();
    final hiddenCount = files.length - previewCount;
    final cardColor = palette.darkPanels
        ? const Color(0xff202020)
        : palette.surface.withValues(alpha: 0.98);
    final footerColor = palette.darkPanels
        ? const Color(0xff242424)
        : palette.softGrey.withValues(alpha: 0.78);
    return Container(
      key: const ValueKey('turn-activity-summary'),
      width: double.infinity,
      clipBehavior: Clip.antiAlias,
      decoration: BoxDecoration(
        color: cardColor,
        borderRadius: BorderRadius.circular(8),
        border: Border.all(
          color: palette.darkPanels
              ? const Color(0xff424242)
              : palette.line.withValues(alpha: 0.82),
        ),
      ),
      child: Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          _TurnChangeFileCardHeader(
            fileCount: files.length,
            added: added,
            removed: removed,
            controls: turnChangeControls,
            workspacePath: workspacePath,
            firstFile: files.first,
            onShowFileInReview: onShowFileInReview,
          ),
          Divider(
            height: 1,
            thickness: 1,
            color: palette.darkPanels
                ? const Color(0xff383838)
                : palette.line.withValues(alpha: 0.74),
          ),
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 8),
            child: Column(
              children: [
                for (var index = 0; index < visibleFiles.length; index++) ...[
                  _TurnChangeFileCardRow(
                    file: visibleFiles[index],
                    workspacePath: workspacePath,
                    onShowFileInReview: onShowFileInReview,
                    onOpenArtifact: onOpenArtifact,
                  ),
                  if (index != visibleFiles.length - 1)
                    const SizedBox(height: 10),
                ],
              ],
            ),
          ),
          if (hiddenCount > 0)
            _TurnChangeMoreFilesButton(
              hiddenCount: hiddenCount,
              expanded: showAllFiles,
              backgroundColor: footerColor,
              onPressed: onToggleShowAllFiles,
            ),
        ],
      ),
    );
  }
}

class _TurnChangeFileCardHeader extends StatelessWidget {
  const _TurnChangeFileCardHeader({
    required this.fileCount,
    required this.added,
    required this.removed,
    required this.controls,
    required this.workspacePath,
    required this.firstFile,
    required this.onShowFileInReview,
  });

  final int fileCount;
  final int added;
  final int removed;
  final TurnChangeSummaryControls? controls;
  final String workspacePath;
  final DiffFileSummary firstFile;
  final ValueChanged<String> onShowFileInReview;

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;
    final textSize = responsiveToolCallFontSize(context);
    return Padding(
      padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 12),
      child: LayoutBuilder(
        builder: (context, constraints) {
          final compact = constraints.maxWidth < 460;
          final identity = Row(
            mainAxisSize: MainAxisSize.min,
            children: [
              _TurnChangeHeaderIcon(palette: palette),
              const SizedBox(width: 10),
              Flexible(
                child: Column(
                  mainAxisSize: MainAxisSize.min,
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      fileCount == 1
                          ? 'Edited 1 file'
                          : 'Edited $fileCount files',
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: TextStyle(
                        color: palette.text,
                        fontSize: textSize,
                        height: 1.1,
                        fontWeight: palette.strongFontWeight,
                      ),
                    ),
                    const SizedBox(height: 5),
                    _TurnChangeDiffTotals(
                      added: added,
                      removed: removed,
                      fontSize: textSize,
                    ),
                  ],
                ),
              ),
            ],
          );
          final actions = Wrap(
            spacing: 8,
            runSpacing: 6,
            crossAxisAlignment: WrapCrossAlignment.center,
            alignment: WrapAlignment.end,
            children: [
              if (controls != null)
                _TurnChangeHeaderAction(
                  label: controls!.reverted ? 'Redo' : 'Undo',
                  icon: controls!.icon,
                  busy: controls!.busy,
                  tooltip: controls!.tooltip,
                  onPressed: controls!.busy ? null : controls!.onPressed,
                ),
              _TurnChangeReviewButton(
                onPressed: () {
                  final link =
                      ArtifactFileLink.fromPath(firstFile.path, workspacePath);
                  final reviewPath = link.reviewPath.trim().isEmpty
                      ? firstFile.path
                      : link.reviewPath;
                  onShowFileInReview(reviewPath);
                },
              ),
            ],
          );
          if (compact) {
            return Column(
              mainAxisSize: MainAxisSize.min,
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                identity,
                const SizedBox(height: 10),
                Align(
                  alignment: Alignment.centerRight,
                  child: actions,
                ),
              ],
            );
          }
          return Row(
            children: [
              Expanded(child: identity),
              const SizedBox(width: 12),
              actions,
            ],
          );
        },
      ),
    );
  }
}

class _TurnChangeHeaderIcon extends StatelessWidget {
  const _TurnChangeHeaderIcon({required this.palette});

  final TasteCodePalette palette;

  @override
  Widget build(BuildContext context) {
    return Container(
      width: 40,
      height: 40,
      decoration: BoxDecoration(
        color: palette.darkPanels ? const Color(0xff141414) : palette.softGrey,
        borderRadius: BorderRadius.circular(8),
      ),
      child: Center(
        child: Container(
          width: 20,
          height: 20,
          decoration: BoxDecoration(
            borderRadius: BorderRadius.circular(5),
            border: Border.all(
              color:
                  palette.darkPanels ? const Color(0xffd6d6d6) : palette.muted,
              width: 1.5,
            ),
          ),
          child: Icon(
            Icons.add_rounded,
            size: 15,
            color: palette.darkPanels ? const Color(0xffd6d6d6) : palette.muted,
          ),
        ),
      ),
    );
  }
}

class _TurnChangeHeaderAction extends StatelessWidget {
  const _TurnChangeHeaderAction({
    required this.label,
    required this.icon,
    required this.busy,
    required this.tooltip,
    required this.onPressed,
  });

  final String label;
  final IconData icon;
  final bool busy;
  final String tooltip;
  final VoidCallback? onPressed;

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;
    final textSize = responsiveToolCallFontSize(context);
    return Tooltip(
      message: busy ? 'Applying latest turn patch' : tooltip,
      child: InkWell(
        borderRadius: BorderRadius.circular(8),
        onTap: onPressed,
        child: Padding(
          padding: const EdgeInsets.symmetric(horizontal: 3, vertical: 4),
          child: Row(
            mainAxisSize: MainAxisSize.min,
            children: [
              Text(
                label,
                style: TextStyle(
                  color: onPressed == null
                      ? palette.muted.withValues(alpha: 0.6)
                      : palette.text,
                  fontSize: textSize,
                  fontWeight: palette.strongFontWeight,
                ),
              ),
              const SizedBox(width: 6),
              busy
                  ? SizedBox(
                      width: 12,
                      height: 12,
                      child: CircularProgressIndicator(
                        strokeWidth: 1.4,
                        color: palette.text,
                      ),
                    )
                  : Icon(
                      icon,
                      size: 16,
                      color: onPressed == null
                          ? palette.muted.withValues(alpha: 0.6)
                          : palette.text,
                    ),
            ],
          ),
        ),
      ),
    );
  }
}

class _TurnChangeReviewButton extends StatelessWidget {
  const _TurnChangeReviewButton({required this.onPressed});

  final VoidCallback onPressed;

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;
    final mobile = isMobileLayout(context);
    final textSize = responsiveToolCallFontSize(context) - (mobile ? 1 : 0);
    return Tooltip(
      message: 'Open changed files in Review',
      child: InkWell(
        borderRadius: BorderRadius.circular(mobile ? 6 : 8),
        onTap: onPressed,
        child: Container(
          height: mobile ? 24 : 32,
          padding: EdgeInsets.symmetric(horizontal: mobile ? 8 : 12),
          alignment: Alignment.center,
          decoration: BoxDecoration(
            color: palette.darkPanels
                ? const Color(0xff2a2a2a)
                : palette.softGrey.withValues(alpha: 0.78),
            borderRadius: BorderRadius.circular(mobile ? 6 : 8),
            border: Border.all(
              color: palette.darkPanels
                  ? const Color(0xff484848)
                  : palette.line.withValues(alpha: 0.9),
              width: mobile ? 1 : 1.2,
            ),
          ),
          child: Text(
            'Review',
            style: TextStyle(
              color: palette.text,
              fontSize: textSize,
              height: 1,
              fontWeight: palette.strongFontWeight,
            ),
          ),
        ),
      ),
    );
  }
}

class _TurnChangeFileCardRow extends StatelessWidget {
  const _TurnChangeFileCardRow({
    required this.file,
    required this.workspacePath,
    required this.onShowFileInReview,
    required this.onOpenArtifact,
  });

  final DiffFileSummary file;
  final String workspacePath;
  final ValueChanged<String> onShowFileInReview;
  final Future<void> Function(String path, ArtifactOpenAction action)
      onOpenArtifact;

  @override
  Widget build(BuildContext context) {
    final link = ArtifactFileLink.fromPath(file.path, workspacePath);
    final reviewPath =
        link.reviewPath.trim().isEmpty ? file.path : link.reviewPath;
    return GestureDetector(
      behavior: HitTestBehavior.opaque,
      onTap: () => onShowFileInReview(reviewPath),
      onSecondaryTapDown: (details) => showArtifactLinkMenu(
        context,
        details.globalPosition,
        link,
        onOpenArtifact,
      ),
      child: MouseRegion(
        cursor: SystemMouseCursors.click,
        child: Tooltip(
          message: link.reviewPath,
          child: Row(
            children: [
              Expanded(
                child: _TurnChangeFilePathText(path: link.displayPath),
              ),
              const SizedBox(width: 12),
              _TurnChangeDiffTotals(
                added: file.added,
                removed: file.removed,
                fontSize: responsiveToolCallFontSize(context),
              ),
            ],
          ),
        ),
      ),
    );
  }
}

class _TurnChangeFilePathText extends StatelessWidget {
  const _TurnChangeFilePathText({required this.path});

  final String path;

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;
    final normalized = path.replaceAll('\\', '/');
    final slash = normalized.lastIndexOf('/');
    final directory = slash < 0 ? '' : normalized.substring(0, slash + 1);
    final filename = slash < 0 ? normalized : normalized.substring(slash + 1);
    final textStyle = TextStyle(
      fontSize: responsiveToolCallFontSize(context),
      height: 1.15,
      fontWeight: tcAppFontWeight,
      letterSpacing: 0,
    );
    return Row(
      children: [
        if (directory.isNotEmpty)
          Flexible(
            fit: FlexFit.loose,
            child: Text(
              directory,
              maxLines: 1,
              softWrap: false,
              overflow: TextOverflow.ellipsis,
              style: textStyle.copyWith(
                color: palette.muted.withValues(alpha: 0.78),
              ),
            ),
          ),
        Flexible(
          fit: FlexFit.loose,
          child: Text(
            filename,
            maxLines: 1,
            softWrap: false,
            overflow: TextOverflow.ellipsis,
            style: textStyle.copyWith(color: palette.text),
          ),
        ),
      ],
    );
  }
}

class _TurnChangeDiffTotals extends StatelessWidget {
  const _TurnChangeDiffTotals({
    required this.added,
    required this.removed,
    required this.fontSize,
  });

  final int added;
  final int removed;
  final double fontSize;

  @override
  Widget build(BuildContext context) {
    return Row(
      mainAxisSize: MainAxisSize.min,
      children: [
        Text(
          '+$added',
          style: TextStyle(
            color: context.tcPalette.green,
            fontSize: fontSize,
            fontWeight: context.tcPalette.strongFontWeight,
            height: 1.1,
          ),
        ),
        const SizedBox(width: 5),
        Text(
          '-$removed',
          style: TextStyle(
            color: context.tcPalette.red,
            fontSize: fontSize,
            fontWeight: context.tcPalette.strongFontWeight,
            height: 1.1,
          ),
        ),
      ],
    );
  }
}

class _TurnChangeMoreFilesButton extends StatelessWidget {
  const _TurnChangeMoreFilesButton({
    required this.hiddenCount,
    required this.expanded,
    required this.backgroundColor,
    required this.onPressed,
  });

  final int hiddenCount;
  final bool expanded;
  final Color backgroundColor;
  final VoidCallback onPressed;

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;
    final textSize = responsiveToolCallFontSize(context);
    return Material(
      color: backgroundColor,
      child: InkWell(
        key: const ValueKey('turn-change-more-files'),
        onTap: onPressed,
        child: Padding(
          padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 10),
          child: Row(
            mainAxisSize: MainAxisSize.min,
            children: [
              Text(
                expanded ? 'Show fewer files' : 'Show $hiddenCount more files',
                style: TextStyle(
                  color: palette.text,
                  fontSize: textSize,
                  height: 1,
                  fontWeight: palette.strongFontWeight,
                ),
              ),
              const SizedBox(width: 8),
              Icon(
                expanded
                    ? Icons.keyboard_arrow_up_rounded
                    : Icons.keyboard_arrow_down_rounded,
                size: 20,
                color: palette.text,
              ),
            ],
          ),
        ),
      ),
    );
  }
}

String _formatWorkedForDuration(Duration duration) {
  final safe = duration.isNegative ? Duration.zero : duration;
  final totalSeconds = safe.inSeconds;
  final hours = totalSeconds ~/ 3600;
  final minutes = (totalSeconds % 3600) ~/ 60;
  final seconds = totalSeconds % 60;
  if (hours > 0) {
    return '${hours}h ${minutes}m ${seconds}s';
  }
  if (minutes > 0) {
    return '${minutes}m ${seconds}s';
  }
  return '${seconds}s';
}

bool _hasRenderableWorkTranscript(List<ConversationElement> elements) {
  for (final element in elements) {
    switch (element.kind) {
      case ConversationElementKind.steerPrompt:
        break;
      case ConversationElementKind.text:
      case ConversationElementKind.reasoning:
        if (element.text.trim().isNotEmpty) {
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

/// Renders a run of tool calls as compact inline chips laid out on a single
/// wrapping line, with an optional group summary ("3 tools · +12 -3") and a
/// stop button while running. Tapping the block expands to reveal the full
/// per-tool [_ToolRow] detail list (reused from [_TurnActivitySummary]).
class _TurnActivityChips extends StatefulWidget {
  const _TurnActivityChips({
    required this.display,
    this.toolLoopActive = false,
    this.onStopRunningTool,
    this.turnChangeControls,
    this.assistantText = '',
    this.assistantPreviewText = '',
    this.allowExpandedDetails = true,
    this.initiallyExpanded = false,
    this.showCollapsedRowWhenExpanded = true,
    required this.workspacePath,
    required this.runtimeBaseUrl,
    required this.onShowArtifactInReview,
    required this.onShowFileInReview,
    required this.onOpenBrowserTarget,
    required this.onOpenArtifact,
  });

  final TurnActivitySummaryDisplay display;
  final bool toolLoopActive;
  final VoidCallback? onStopRunningTool;
  final TurnChangeSummaryControls? turnChangeControls;
  final String assistantText;
  final String assistantPreviewText;
  final bool allowExpandedDetails;
  final bool initiallyExpanded;
  final bool showCollapsedRowWhenExpanded;
  final String workspacePath;
  final String runtimeBaseUrl;
  final ValueChanged<String> onShowArtifactInReview;
  final ValueChanged<String> onShowFileInReview;
  final ValueChanged<String> onOpenBrowserTarget;
  final Future<void> Function(String path, ArtifactOpenAction action)
      onOpenArtifact;

  @override
  State<_TurnActivityChips> createState() => _TurnActivityChipsState();
}

class _TurnActivityChipsState extends State<_TurnActivityChips> {
  late bool _expanded = widget.initiallyExpanded;

  @override
  Widget build(BuildContext context) {
    final display = widget.display;
    if (!display.hasActivity) {
      return const SizedBox.shrink();
    }
    final palette = context.tcPalette;
    final running = display.status == TurnActivityStatus.running;
    final toolLoopActive =
        display.activeToolLoop || running || widget.toolLoopActive;
    final hasExpandedDetails = widget.allowExpandedDetails &&
        (display.tools.isNotEmpty || display.changedFiles.isNotEmpty);
    final assistantPreview = widget.assistantPreviewText.trim();
    final controls = widget.turnChangeControls;
    final summaryRevealKey = Object.hash(
      display.collapsedLabel,
      display.status,
      display.toolCount,
      display.changedFiles.length,
    );

    List<Widget> buildChips(double? maxToolChipWidth) {
      final chips = <Widget>[
        for (final toolDisplay in display.tools) ...[
          _toolChipForDisplay(
            toolDisplay,
            context,
            maxWidth: maxToolChipWidth,
          ),
          const SizedBox(width: 6),
        ],
      ];

      final groupSummary = _toolGroupSummaryLabel(display);
      if (groupSummary.isNotEmpty) {
        chips.add(
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: 2, vertical: 0),
            child: Text(
              groupSummary,
              maxLines: 1,
              softWrap: false,
              overflow: TextOverflow.ellipsis,
              style: TextStyle(
                color: palette.muted,
                fontSize: responsiveToolCallFontSize(context) - 1,
                fontWeight: tcAppFontWeight,
              ),
            ),
          ),
        );
      }
      if (running && widget.onStopRunningTool != null) {
        chips.add(_ToolStopButton(onStop: widget.onStopRunningTool!));
      } else if (controls != null) {
        chips.add(_TurnChangeSummaryButton(controls: controls));
      }
      // Drop any trailing spacer so the row doesn't carry extra width at the end.
      if (chips.isNotEmpty && chips.last is SizedBox) {
        chips.removeLast();
      }
      return chips;
    }

    // Tool chips render on a single line inside a horizontally scrollable row
    // — they never wrap/break to a second line, so a tool group always reads as
    // one compact line (overflow is reached by scrolling, not by stacking).
    // SizedBox(width: double.infinity) stretches the scroll track to the full
    // conversation width (capped by the chat's max width upstream) so a short
    // tool group still spans the whole line instead of hugging its content.
    //
    // The scroll view gives its child unbounded horizontal space. Without an
    // explicit per-chip cap, a long running bash command can measure at its full
    // text width and make the visible row feel much wider than the conversation.
    // Cap each chip to the viewport so the command ellipsizes first; users can
    // still expand the row for full details.
    final wrappedChips = LayoutBuilder(
      builder: (context, constraints) {
        final maxToolChipWidth = constraints.maxWidth.isFinite
            ? math.max(144.0, constraints.maxWidth - 12.0)
            : null;
        return SizedBox(
          width: double.infinity,
          child: SingleChildScrollView(
            key: const ValueKey('turn-activity-chips'),
            scrollDirection: Axis.horizontal,
            padding: EdgeInsets.zero,
            child: Row(
              mainAxisSize: MainAxisSize.min,
              crossAxisAlignment: CrossAxisAlignment.center,
              children: buildChips(maxToolChipWidth),
            ),
          ),
        );
      },
    );
    final collapsedRow = toolLoopActive
        ? wrappedChips
        : CompactSummaryBlurryReveal(
            revealKey: summaryRevealKey,
            child: wrappedChips,
          );

    final expandedChangedFiles =
        _expandedChangedFilesForDisplay(display, widget.workspacePath);
    final changedFiles = expandedChangedFiles.take(8).toList();
    final extraFiles = expandedChangedFiles.length - changedFiles.length;
    final imageRefs = _toolImageAssetRefs(
      display.tools.map((toolDisplay) => toolDisplay.tool),
      workspacePath: widget.workspacePath,
    );

    return InkWell(
      key: const ValueKey('turn-activity-summary'),
      onTap: !hasExpandedDetails
          ? null
          : () {
              setState(() {
                _expanded = !_expanded;
              });
            },
      child: AnimatedContainer(
        duration: const Duration(milliseconds: 180),
        curve: Curves.easeOutCubic,
        width: double.infinity,
        padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 1),
        decoration: BoxDecoration(
          color: Colors.transparent,
          borderRadius: BorderRadius.circular(5),
        ),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            if ((controls?.error.trim().isNotEmpty ?? false)) ...[
              const SizedBox(height: 6),
              Text(
                controls!.error,
                maxLines: 2,
                overflow: TextOverflow.ellipsis,
                style: TextStyle(
                  color: palette.muted,
                  fontSize: 12,
                  height: 1.25,
                ),
              ),
            ],
            if (!_expanded || widget.showCollapsedRowWhenExpanded) collapsedRow,
            if (assistantPreview.isNotEmpty) ...[
              const SizedBox(height: 6),
              _SmoothWordRevealText(
                assistantPreview,
                key: const ValueKey('turn-activity-assistant-summary'),
                revealKey: Object.hash('turn-activity-assistant-summary',
                    widget.assistantText, assistantPreview),
                softWrap: true,
                style: TextStyle(
                  color: palette.text,
                  fontSize: responsiveToolCallFontSize(context),
                  height: 1.35,
                  fontWeight: tcAppFontWeight,
                ),
              ),
            ],
            if (!_expanded && imageRefs.isNotEmpty) ...[
              const SizedBox(height: 8),
              _ToolImageAssetsPreview(
                imageRefs: imageRefs.take(6).toList(growable: false),
                runtimeBaseUrl: widget.runtimeBaseUrl,
                compact: true,
                onOpenArtifact: widget.onOpenArtifact,
              ),
            ],
            if (_expanded) ...[
              const SizedBox(height: 8),
              for (final toolDisplay in display.tools) ...[
                KeyedSubtree(
                  key: ValueKey('tool-row-${toolDisplay.tool.id}'),
                  child: KeyedSubtree(
                    key: const ValueKey('tool-row'),
                    child: _ToolRow(
                      tool: toolDisplay.tool,
                      onStopRunningTool: widget.onStopRunningTool,
                      workspacePath: widget.workspacePath,
                      runtimeBaseUrl: widget.runtimeBaseUrl,
                      onShowArtifactInReview: widget.onShowArtifactInReview,
                      onOpenBrowserTarget: widget.onOpenBrowserTarget,
                      onOpenArtifact: widget.onOpenArtifact,
                    ),
                  ),
                ),
                const SizedBox(height: 4),
              ],
              if (changedFiles.isNotEmpty) ...[
                const SizedBox(height: 2),
                for (var index = 0; index < changedFiles.length; index++) ...[
                  _TurnSummaryFileRow(
                    file: changedFiles[index],
                    workspacePath: widget.workspacePath,
                    onShowFileInReview: widget.onShowFileInReview,
                    onOpenBrowserTarget: widget.onOpenBrowserTarget,
                    onOpenArtifact: widget.onOpenArtifact,
                  ),
                  if (index != changedFiles.length - 1)
                    const SizedBox(height: 6),
                ],
                if (extraFiles > 0) ...[
                  const SizedBox(height: 6),
                  Text(
                    '+$extraFiles more files',
                    style: TextStyle(
                      color: palette.muted,
                      fontSize: responsiveToolCallFontSize(context),
                    ),
                  ),
                ],
              ],
            ],
          ],
        ),
      ),
    );
  }

  Widget _toolChipForDisplay(
    TurnActivityToolDisplay toolDisplay,
    BuildContext context, {
    double? maxWidth,
  }) {
    final palette = context.tcPalette;
    final tool = toolDisplay.tool;
    final changeTitleColor = toolDisplay.summary.color == tcMuted
        ? tcToolDoneText
        : toolDisplay.summary.color;
    final titleColor = palette.brightness == Brightness.light
        ? (tool.running
            ? palette.toolRunningText
            : isFileChangeTool(tool)
                ? changeTitleColor
                : palette.toolDoneText)
        : tool.running
            ? tcToolRunningText
            : isFileChangeTool(tool)
                ? changeTitleColor
                : tcToolDoneText;
    return _ToolChip(
      tool: tool,
      titleColor: titleColor,
      maxWidth: maxWidth,
    );
  }
}

/// Compact trailing summary for a group of chips, e.g. "3 tools · +12 -3".
String _toolGroupSummaryLabel(TurnActivitySummaryDisplay display) {
  final parts = <String>[];
  if (display.toolCount > 1) {
    parts.add('${display.toolCount} tools');
  }
  if (display.changedFileCount > 0) {
    parts.add(display.changedFileCount == 1
        ? '1 file changed'
        : '${display.changedFileCount} files changed');
  }
  if (display.added > 0 || display.removed > 0) {
    parts.add('+${display.added} -${display.removed}');
  }
  return parts.join(' · ');
}

List<DiffFileSummary> _expandedChangedFilesForDisplay(
  TurnActivitySummaryDisplay display,
  String workspacePath,
) {
  final representedPaths = display.tools
      .where((toolDisplay) => isFileChangeTool(toolDisplay.tool))
      .map((toolDisplay) => toolDisplay.summary.filePath.trim())
      .where((path) => path.isNotEmpty)
      .map((path) {
    final reviewPath = artifactReviewPath(path, workspacePath);
    return reviewPath.isEmpty ? path : reviewPath;
  }).toList(growable: false);
  if (representedPaths.isEmpty) {
    return display.changedFiles;
  }
  return display.changedFiles.where((file) {
    final reviewPath = artifactReviewPath(file.path, workspacePath);
    final filePath = reviewPath.isEmpty ? file.path : reviewPath;
    return !representedPaths.any(
      (path) => artifactPathMatchesDiff(path, filePath),
    );
  }).toList(growable: false);
}

String _statuslessTurnActivityLabel(String label) {
  final parts = label.split(' · ').map((part) => part.trim()).where((part) {
    final normalized = part.toLowerCase();
    return normalized != 'success' &&
        normalized != 'failed' &&
        normalized != 'fail' &&
        normalized != 'failure' &&
        normalized != 'error';
  }).toList();
  return parts.isEmpty ? label : parts.join(' · ');
}

class _TurnActivityCollapsedLabelText extends StatelessWidget {
  const _TurnActivityCollapsedLabelText({
    required this.label,
    required this.added,
    required this.removed,
    required this.color,
  });

  final String label;
  final int added;
  final int removed;
  final Color color;

  @override
  Widget build(BuildContext context) {
    final baseStyle = TextStyle(
      color: color,
      fontSize: responsiveToolCallFontSize(context),
      fontWeight: tcAppFontWeight,
      letterSpacing: 0,
    );
    final totals = '+$added -$removed';
    final totalsStart = label.indexOf(totals);
    if (totalsStart < 0) {
      return Text(
        label,
        maxLines: 1,
        softWrap: false,
        overflow: TextOverflow.ellipsis,
        style: baseStyle,
      );
    }
    final beforeTotals = label.substring(0, totalsStart);
    final afterTotals = label.substring(totalsStart + totals.length);
    return Text.rich(
      TextSpan(
        style: baseStyle,
        children: [
          if (beforeTotals.isNotEmpty) TextSpan(text: beforeTotals),
          TextSpan(
            text: '+$added',
            style: const TextStyle(color: tcGreen),
          ),
          const TextSpan(text: ' '),
          TextSpan(
            text: '-$removed',
            style: const TextStyle(color: tcRed),
          ),
          if (afterTotals.isNotEmpty) TextSpan(text: afterTotals),
        ],
      ),
      maxLines: 1,
      softWrap: false,
      overflow: TextOverflow.ellipsis,
    );
  }
}

class _SummaryPill extends StatelessWidget {
  const _SummaryPill({
    required this.label,
    required this.value,
    required this.color,
  });

  final String label;
  final String value;
  final Color color;

  @override
  Widget build(BuildContext context) {
    return Text(
      '$label $value',
      maxLines: 1,
      softWrap: false,
      overflow: TextOverflow.ellipsis,
      style: TextStyle(
        color: color,
        fontSize: 11,
        fontWeight: tcAppFontWeight,
      ),
    );
  }
}

class _RunningToolRevealText extends StatefulWidget {
  const _RunningToolRevealText(
    this.text, {
    required this.style,
    this.maxLines,
    this.overflow,
    this.trailing,
  });

  final String text;
  final TextStyle style;
  final int? maxLines;
  final TextOverflow? overflow;
  final Widget? trailing;

  @override
  State<_RunningToolRevealText> createState() => _RunningToolRevealTextState();
}

class _RunningToolRevealTextState extends State<_RunningToolRevealText>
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
    final effectiveStyle = widget.style.copyWith(
      color: Colors.white,
      fontWeight: widget.style.fontWeight ?? tcAppFontWeight,
      letterSpacing: widget.style.letterSpacing ?? 0,
    );
    final label = Text(
      widget.text,
      maxLines: widget.maxLines,
      softWrap: widget.maxLines == 1 ? false : null,
      overflow: widget.overflow,
      style: effectiveStyle,
    );
    final labelWithTrailing = widget.trailing == null
        ? label
        : Row(
            mainAxisSize: MainAxisSize.min,
            children: [
              Flexible(child: label),
              const SizedBox(width: 6),
              widget.trailing!,
            ],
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
      child: labelWithTrailing,
    );
  }
}
