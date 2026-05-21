// Extracted from conversation.dart to keep conversation UI maintainable.
part of '../../main.dart';

class _MessageView extends StatelessWidget {
  const _MessageView({
    required this.message,
    required this.onAnswerAsk,
    required this.onStopTurn,
    required this.workspacePath,
    required this.runtimeBaseUrl,
    required this.onShowArtifactInReview,
    required this.onOpenBrowserTarget,
    required this.onOpenArtifact,
    this.turnChangeControls,
    this.isLatestAssistant = false,
  });

  final ChatMessage message;
  final Future<void> Function(RuntimeAsk ask, String answer) onAnswerAsk;
  final VoidCallback onStopTurn;
  final String workspacePath;
  final String runtimeBaseUrl;
  final ValueChanged<String> onShowArtifactInReview;
  final ValueChanged<String> onOpenBrowserTarget;
  final Future<void> Function(String path, ArtifactOpenAction action)
      onOpenArtifact;
  final TurnChangeSummaryControls? turnChangeControls;
  final bool isLatestAssistant;

  @override
  Widget build(BuildContext context) {
    final isUser = message.role == MessageRole.user;
    final now = DateTime.now();
    final displayElements = message.displayElements;
    final hasToolActivity = displayElements.any(
      (element) => element.kind == ConversationElementKind.tool,
    );
    final toolLoopCount = _conversationToolLoopCount(displayElements);
    final turnSummary = message.turnDone
        ? (message.turnSummary ??
            (message.tools.isNotEmpty
                ? buildTurnToolSummary(
                    message.tools.values.toList(),
                    workspacePath: workspacePath,
                  )
                : null))
        : null;
    final copyText = formatChatMessageCopyText(message);
    if (isUser) {
      final userTextImageLinks = message.attachments.isEmpty
          ? extractArtifactFileLinks(message.text, workspacePath)
              .where(_artifactLinkIsImage)
              .toList(growable: false)
          : const <ArtifactFileLink>[];
      final mobile = _isMobileLayout(context);
      return _MessageTimestampOnHover(
        message: message,
        alignment: CrossAxisAlignment.end,
        timestampPadding: const EdgeInsets.only(top: 4, right: 4),
        child: Padding(
          padding: EdgeInsets.symmetric(vertical: mobile ? 6 : 10),
          child: LayoutBuilder(
            builder: (context, constraints) {
              final copyButtonWidth = copyText.trim().isNotEmpty ? 34.0 : 0.0;
              final maxBubbleWidth = mobile
                  ? math.min(
                      constraints.maxWidth * 0.78,
                      math.max(180.0, constraints.maxWidth - copyButtonWidth),
                    )
                  : math.min(
                      620.0,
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
                        padding: EdgeInsets.symmetric(
                          horizontal: mobile ? 15 : 16,
                          vertical: mobile ? 9 : 10,
                        ),
                        decoration: BoxDecoration(
                          color: mobile ? const Color(0xfff1f3f4) : _softGrey,
                          borderRadius: BorderRadius.circular(mobile ? 22 : 14),
                        ),
                        child: Column(
                          crossAxisAlignment: CrossAxisAlignment.start,
                          mainAxisSize: MainAxisSize.min,
                          children: [
                            if (message.text.trim().isNotEmpty)
                              SelectableText(
                                message.text,
                                style: const TextStyle(
                                  color: _conversationText,
                                  fontWeight: _conversationFontWeight,
                                  height: 1.35,
                                ),
                              ),
                            if (message.attachments.isNotEmpty) ...[
                              if (message.text.trim().isNotEmpty)
                                const SizedBox(height: 10),
                              _UserMessageAttachmentsPreview(
                                attachments: message.attachments,
                                onOpenArtifact: onOpenArtifact,
                              ),
                            ],
                            if (userTextImageLinks.isNotEmpty) ...[
                              if (message.text.trim().isNotEmpty)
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
    final fileOnlyActivity = shouldRenderStandaloneTurnSummary(
            summary: turnSummary,
            hasToolActivity: hasToolActivity,
            toolLoopCount: toolLoopCount)
        ? buildTurnActivitySummaryDisplay(
            tools: const [],
            summary: turnSummary,
          )
        : null;
    final mobile = _isMobileLayout(context);
    final assistantBody = Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        if (!mobile)
          Row(
            children: [
              Expanded(
                child: _AssistantTurnStatusLine(message: message, now: now),
              ),
              if (copyText.trim().isNotEmpty)
                _MessageCopyButton(
                  tooltip: 'Copy response',
                  onPressed: () => copyChatMessageText(context, message),
                ),
            ],
          ),
        if (displayElements.isNotEmpty) ...[
          SizedBox(height: mobile ? 0 : 10),
          ..._buildConversationElementWidgets(
            displayElements,
            onAnswerAsk: onAnswerAsk,
            onStopTurn: onStopTurn,
            selectableText: message.turnDone,
            workspacePath: workspacePath,
            runtimeBaseUrl: runtimeBaseUrl,
            onShowArtifactInReview: onShowArtifactInReview,
            onOpenBrowserTarget: onOpenBrowserTarget,
            onOpenArtifact: onOpenArtifact,
            isLatestAssistant: isLatestAssistant,
            assistantText: message.text,
            turnSummary: hasToolActivity ? turnSummary : null,
            turnChangeControls: turnChangeControls,
          ),
        ] else if (!message.turnDone) ...[
          SizedBox(height: mobile ? 2 : 12),
          const _AssistantThinkingLine(),
        ],
        if (!message.turnDone && displayElements.isNotEmpty) ...[
          const SizedBox(height: 8),
          const _StreamingCursorLine(),
        ],
        if (message.workforce != null && !message.workforce!.isEmpty) ...[
          const SizedBox(height: 12),
          _WorkforceProgressBlock(workforce: message.workforce!),
        ],
        if (fileOnlyActivity != null && fileOnlyActivity.hasActivity) ...[
          const SizedBox(height: 12),
          _TurnActivitySummary(
            display: fileOnlyActivity,
            onStopRunningTool: onStopTurn,
            turnChangeControls: turnChangeControls,
            workspacePath: workspacePath,
            runtimeBaseUrl: runtimeBaseUrl,
            onShowArtifactInReview: onShowArtifactInReview,
            onOpenBrowserTarget: onOpenBrowserTarget,
            onOpenArtifact: onOpenArtifact,
          ),
        ],
        if (mobile && (message.turnDone || copyText.trim().isNotEmpty)) ...[
          const SizedBox(height: 14),
          _MobileAssistantActionBar(
            onCopy: copyText.trim().isEmpty
                ? null
                : () => copyChatMessageText(context, message),
          ),
        ],
      ],
    );
    return _MessageTimestampOnHover(
      message: message,
      alignment: CrossAxisAlignment.start,
      timestampPadding: const EdgeInsets.only(top: 6),
      child: AnimatedSize(
        duration: const Duration(milliseconds: 220),
        curve: Curves.easeOutCubic,
        alignment: Alignment.topCenter,
        child: Container(
          width: double.infinity,
          padding: EdgeInsets.symmetric(vertical: mobile ? 14 : 18),
          decoration: mobile
              ? null
              : const BoxDecoration(
                  border: Border(bottom: BorderSide(color: _line)),
                ),
          child: assistantBody,
        ),
      ),
    );
  }
}

class _MobileAssistantActionBar extends StatelessWidget {
  const _MobileAssistantActionBar({required this.onCopy});

  final VoidCallback? onCopy;

  @override
  Widget build(BuildContext context) {
    return Row(
      children: [
        _MobileAssistantActionButton(
          tooltip: 'Listen',
          icon: Icons.volume_up_outlined,
          onPressed: () {},
        ),
        _MobileAssistantActionButton(
          tooltip: 'Thumbs up',
          icon: Icons.thumb_up_alt_outlined,
          onPressed: () {},
        ),
        _MobileAssistantActionButton(
          tooltip: 'Thumbs down',
          icon: Icons.thumb_down_alt_outlined,
          onPressed: () {},
        ),
        _MobileAssistantActionButton(
          tooltip: 'Copy response',
          icon: Icons.copy_rounded,
          onPressed: onCopy,
        ),
        _MobileAssistantActionButton(
          tooltip: 'More',
          icon: Icons.more_vert_rounded,
          onPressed: () {},
        ),
      ],
    );
  }
}

class _MobileAssistantActionButton extends StatelessWidget {
  const _MobileAssistantActionButton({
    required this.tooltip,
    required this.icon,
    required this.onPressed,
  });

  final String tooltip;
  final IconData icon;
  final VoidCallback? onPressed;

  @override
  Widget build(BuildContext context) {
    return IconButton(
      tooltip: tooltip,
      visualDensity: VisualDensity.compact,
      padding: EdgeInsets.zero,
      constraints: const BoxConstraints.tightFor(width: 34, height: 34),
      onPressed: onPressed,
      icon: Icon(icon, size: 18, color: _muted),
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
                style: const TextStyle(
                  color: _muted,
                  fontSize: 11,
                  fontWeight: _appFontWeight,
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
    return Wrap(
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
    );
  }
}

class _UserMessageImageAttachmentCard extends StatelessWidget {
  const _UserMessageImageAttachmentCard({
    required this.attachment,
    required this.onOpenArtifact,
  });

  final ChatAttachment attachment;
  final Future<void> Function(String path, ArtifactOpenAction action)
      onOpenArtifact;

  @override
  Widget build(BuildContext context) {
    final path = attachment.path.trim();
    final file = !kIsWeb && path.isNotEmpty ? io.File(path) : null;
    final exists = file?.existsSync() ?? false;
    final label =
        attachment.name.trim().isEmpty ? path : attachment.name.trim();
    return Container(
      width: 190,
      decoration: BoxDecoration(
        color: const Color(0x16000000),
        borderRadius: BorderRadius.circular(10),
        border: Border.all(color: const Color(0x303b4352)),
      ),
      clipBehavior: Clip.antiAlias,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        mainAxisSize: MainAxisSize.min,
        children: [
          InkWell(
            onTap: exists
                ? () => onOpenArtifact(path, ArtifactOpenAction.finder)
                : null,
            child: SizedBox(
              width: double.infinity,
              height: 128,
              child: exists
                  ? Image.file(
                      file!,
                      fit: BoxFit.cover,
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
                const Icon(Icons.image_outlined, size: 14, color: _blue),
                const SizedBox(width: 6),
                Expanded(
                  child: Text(
                    label,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: const TextStyle(
                      color: _muted,
                      fontSize: 11,
                      fontWeight: _appFontWeight,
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
          color: const Color(0x16000000),
          borderRadius: BorderRadius.circular(999),
          border: Border.all(color: const Color(0x303b4352)),
        ),
        child: Row(
          mainAxisSize: MainAxisSize.min,
          children: [
            const Icon(Icons.attach_file, size: 14, color: _yellow),
            const SizedBox(width: 6),
            Flexible(
              child: Text(
                label,
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
                style: const TextStyle(
                  color: _conversationText,
                  fontSize: 11,
                  fontWeight: _appFontWeight,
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
      color: _terminalBackground,
      padding: const EdgeInsets.all(10),
      child: Column(
        mainAxisAlignment: MainAxisAlignment.center,
        children: [
          Icon(icon, color: _muted, size: 24),
          const SizedBox(height: 6),
          Text(
            label,
            maxLines: 2,
            overflow: TextOverflow.ellipsis,
            textAlign: TextAlign.center,
            style: const TextStyle(
              color: _muted,
              fontSize: 10,
              fontWeight: _appFontWeight,
            ),
          ),
        ],
      ),
    );
  }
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
          width: 28,
          height: 28,
          alignment: Alignment.center,
          decoration: BoxDecoration(
            color: Colors.transparent,
            borderRadius: BorderRadius.circular(9),
          ),
          child: const Icon(
            Icons.content_copy,
            size: 14,
            color: _muted,
          ),
        ),
      ),
    );
  }
}

class _AssistantTurnStatusLine extends StatelessWidget {
  const _AssistantTurnStatusLine({
    required this.message,
    required this.now,
  });

  final ChatMessage message;
  final DateTime now;

  @override
  Widget build(BuildContext context) {
    final label = assistantTurnStatusLabel(message, now);
    final active = !message.turnDone;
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
        key: ValueKey(active),
        mainAxisSize: MainAxisSize.min,
        children: [
          if (active) ...[
            const _WorkingPulse(size: 13, color: _blue),
            const SizedBox(width: 8),
          ] else ...[
            const Icon(Icons.check_circle_outline, size: 14, color: _muted),
            const SizedBox(width: 7),
          ],
          Text(
            label,
            style: const TextStyle(
              color: _muted,
              fontSize: 12,
              fontWeight: _appFontWeight,
            ),
          ),
        ],
      ),
    );
  }
}

class _AssistantThinkingLine extends StatelessWidget {
  const _AssistantThinkingLine();

  @override
  Widget build(BuildContext context) {
    return const Row(
      mainAxisSize: MainAxisSize.min,
      children: [
        _AnimatedDots(color: _muted),
        SizedBox(width: 8),
        Text(
          'Preparing response',
          style: TextStyle(
            color: _muted,
            fontSize: 12,
            fontWeight: _appFontWeight,
          ),
        ),
      ],
    );
  }
}

class _StreamingCursorLine extends StatelessWidget {
  const _StreamingCursorLine();

  @override
  Widget build(BuildContext context) {
    return const Row(
      mainAxisSize: MainAxisSize.min,
      children: [
        _WorkingPulse(size: 7, color: _yellow),
        SizedBox(width: 7),
        _AnimatedDots(color: _muted),
      ],
    );
  }
}
