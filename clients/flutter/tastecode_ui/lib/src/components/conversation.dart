// Extracted from main.dart to keep UI components and runtime models maintainable.
part of '../../main.dart';

class _ConversationEntrance extends StatefulWidget {
  const _ConversationEntrance({
    super.key,
    required this.child,
  });

  final Widget child;

  @override
  State<_ConversationEntrance> createState() => _ConversationEntranceState();
}

class _ConversationEntranceState extends State<_ConversationEntrance>
    with SingleTickerProviderStateMixin {
  late final AnimationController _controller;
  late final Animation<double> _opacity;
  late final Animation<Offset> _offset;

  @override
  void initState() {
    super.initState();
    _controller = AnimationController(
      vsync: this,
      duration: const Duration(milliseconds: 260),
    );
    final curve = CurvedAnimation(
      parent: _controller,
      curve: Curves.easeOutCubic,
    );
    _opacity = Tween<double>(begin: 0, end: 1).animate(curve);
    _offset = Tween<Offset>(
      begin: const Offset(0, 0.025),
      end: Offset.zero,
    ).animate(curve);
    _controller.forward();
  }

  @override
  void dispose() {
    _controller.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    return FadeTransition(
      opacity: _opacity,
      child: SlideTransition(
        position: _offset,
        child: widget.child,
      ),
    );
  }
}

double _sidebarMaxWidth(double viewportWidth, {required bool showRight}) {
  final reservedForMain = showRight ? 860.0 : 360.0;
  final available = viewportWidth - reservedForMain;
  if (available < _minLeftSidebarWidth) {
    return _minLeftSidebarWidth;
  }
  return available.clamp(_minLeftSidebarWidth, _maxLeftSidebarWidth).toDouble();
}

double _rightPanelMaxWidth(
  double viewportWidth, {
  required bool showLeft,
  required double leftSidebarWidth,
}) {
  final leftFootprint = showLeft ? leftSidebarWidth + 8.0 : 0.0;
  final available = viewportWidth - leftFootprint - 8.0 - 320.0;
  if (available < _minRightPanelWidth) {
    return _minRightPanelWidth;
  }
  return available.clamp(_minRightPanelWidth, _maxRightPanelWidth).toDouble();
}

class _Header extends StatelessWidget {
  const _Header({
    required this.title,
    required this.projectName,
    required this.diff,
    required this.status,
    required this.superpower,
    required this.serverOnline,
    required this.serverStatusDetail,
    required this.leftSidebarVisible,
    required this.rightPanelVisible,
    required this.terminalVisible,
    required this.developerLogsVisible,
    required this.titleBarInset,
    required this.mobileLayout,
    required this.onToggleLeftSidebar,
    required this.onToggleReviewPanel,
    required this.onNewChat,
    required this.onRefreshWorkspace,
    required this.onPrepareCommit,
    required this.onRunGitAction,
    required this.onCopyConversation,
    required this.onToggleTerminal,
    required this.onToggleDeveloperLogs,
    required this.onOpenServerControl,
    required this.onPairRuntime,
  });

  final String title;
  final String projectName;
  final RuntimeDiff? diff;
  final String status;
  final RuntimeSuperpowerStatus? superpower;
  final bool serverOnline;
  final String serverStatusDetail;
  final bool leftSidebarVisible;
  final bool rightPanelVisible;
  final bool terminalVisible;
  final bool developerLogsVisible;
  final double titleBarInset;
  final bool mobileLayout;
  final VoidCallback onToggleLeftSidebar;
  final VoidCallback onToggleReviewPanel;
  final VoidCallback onNewChat;
  final Future<void> Function() onRefreshWorkspace;
  final VoidCallback onPrepareCommit;
  final ValueChanged<RuntimeGitAction> onRunGitAction;
  final VoidCallback onCopyConversation;
  final VoidCallback onToggleTerminal;
  final VoidCallback onToggleDeveloperLogs;
  final VoidCallback onOpenServerControl;
  final VoidCallback onPairRuntime;

  @override
  Widget build(BuildContext context) {
    final totals = _diffTotals(diff);
    final width = MediaQuery.sizeOf(context).width;
    final compact = mobileLayout || width < _tabletBreakpoint;
    final narrow = mobileLayout || width < _mobileBreakpoint;
    final horizontalPadding = mobileLayout ? 10.0 : 10.0;
    final titleBarControlHeight = mobileLayout ? 30.0 : 24.0;
    final titleBarIconSize = mobileLayout ? 18.0 : 15.0;
    final titleBarPillPadding = mobileLayout
        ? const EdgeInsets.symmetric(horizontal: 13, vertical: 6)
        : const EdgeInsets.symmetric(horizontal: 10, vertical: 4);
    final titleBarPillRadius = mobileLayout ? 14.0 : 12.0;
    final titleBarLabelSize = mobileLayout ? 12.0 : 11.0;
    return DragToMoveArea(
      child: Container(
        height: mobileLayout ? 54 : 38,
        padding: EdgeInsets.only(
          left: horizontalPadding + titleBarInset,
          right: horizontalPadding,
        ),
        decoration: const BoxDecoration(
          color: _surface,
          border: Border(bottom: BorderSide(color: _line)),
        ),
        child: Row(
          children: [
            _HeaderIconButton(
              tooltip: mobileLayout ? 'Open projects' : 'Toggle sidebar',
              icon: mobileLayout
                  ? Icons.menu
                  : (leftSidebarVisible
                      ? Icons.view_sidebar
                      : Icons.view_sidebar_outlined),
              selected: !mobileLayout && leftSidebarVisible,
              onPressed: onToggleLeftSidebar,
            ),
            if (!narrow) ...[
              const SizedBox(width: 8),
              Icon(Icons.arrow_back, size: titleBarIconSize, color: _muted),
              const SizedBox(width: 8),
              Icon(Icons.arrow_forward,
                  size: titleBarIconSize, color: const Color(0xff6f7787)),
              const SizedBox(width: 12),
              Container(
                decoration: const BoxDecoration(),
                child: InkWell(
                  borderRadius: BorderRadius.circular(titleBarPillRadius),
                  onTap: onRefreshWorkspace,
                  child: Container(
                    constraints:
                        BoxConstraints(minHeight: titleBarControlHeight),
                    padding: titleBarPillPadding,
                    decoration: BoxDecoration(
                      color: _yellow,
                      borderRadius: BorderRadius.circular(titleBarPillRadius),
                    ),
                    child: Text(
                      'AutoByTaste',
                      style: TextStyle(
                        color: const Color(0xff171c28),
                        fontWeight: _appFontWeight,
                        fontSize: titleBarLabelSize,
                      ),
                    ),
                  ),
                ),
              ),
              const SizedBox(width: 14),
            ] else
              const SizedBox(width: 10),
            Expanded(
              child: Row(
                children: [
                  Flexible(
                    child: Text(
                      title,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: const TextStyle(
                        color: _text,
                        fontSize: 14,
                        fontWeight: _appFontWeight,
                      ),
                    ),
                  ),
                  if (!narrow) ...[
                    const SizedBox(width: 8),
                    Flexible(
                      child: Padding(
                        padding: const EdgeInsets.symmetric(
                          horizontal: 9,
                          vertical: 4,
                        ),
                        child: Text(
                          projectName,
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: const TextStyle(
                            color: _yellow,
                            fontSize: 13,
                            fontWeight: _appStrongFontWeight,
                          ),
                        ),
                      ),
                    ),
                    const SizedBox(width: 8),
                    const Icon(Icons.more_horiz, size: 18, color: _muted),
                  ],
                ],
              ),
            ),
            if (!compact) ...[
              _HeaderIconButton(
                tooltip: 'New chat',
                icon: Icons.play_arrow_outlined,
                onPressed: onNewChat,
              ),
              const SizedBox(width: 8),
              _CommitButton(
                onPrepareCommit: onPrepareCommit,
                onRunGitAction: onRunGitAction,
              ),
              const SizedBox(width: 8),
            ],
            if (!narrow && (superpower?.active ?? false)) ...[
              _SuperpowerGateBadge(status: superpower!),
              const SizedBox(width: 8),
            ],
            if (!narrow)
              _HeaderIconButton(
                tooltip: 'Copy chat',
                icon: Icons.copy_all_outlined,
                onPressed: onCopyConversation,
              ),
            _HeaderIconButton(
              tooltip: 'Server control',
              icon: Icons.dns_outlined,
              onPressed: onOpenServerControl,
            ),
            const SizedBox(width: 4),
            _ServerStatusIndicator(
              online: serverOnline,
              detail: serverStatusDetail,
              onPressed: onOpenServerControl,
            ),
            _HeaderIconButton(
              tooltip: 'Pair mobile device',
              icon: Icons.qr_code_2_outlined,
              onPressed: onPairRuntime,
            ),
            if (!narrow) const _TerminalSplitDivider(axis: Axis.vertical),
            _HeaderIconButton(
              tooltip: terminalVisible ? 'Hide terminal' : 'Show terminal',
              icon: terminalVisible ? Icons.keyboard_hide : Icons.terminal,
              onPressed: onToggleTerminal,
            ),
            const _TerminalSplitDivider(axis: Axis.vertical),
            _HeaderIconButton(
              tooltip: developerLogsVisible
                  ? 'Hide developer logs'
                  : 'Developer logs',
              icon: Icons.bug_report_outlined,
              selected: developerLogsVisible,
              onPressed: onToggleDeveloperLogs,
            ),
            if (mobileLayout) ...[
              const _TerminalSplitDivider(axis: Axis.vertical),
              _HeaderIconButton(
                tooltip: 'Open review panel',
                icon: Icons.fact_check_outlined,
                onPressed: onToggleReviewPanel,
              ),
            ],
            if (!compact) ...[
              const SizedBox(width: 8),
              _DiffBadge(totals: totals),
              const SizedBox(width: 8),
              _HeaderIconButton(
                tooltip: 'Toggle review panel',
                icon: rightPanelVisible
                    ? Icons.vertical_split
                    : Icons.vertical_split_outlined,
                selected: rightPanelVisible,
                onPressed: onToggleReviewPanel,
              ),
            ],
          ],
        ),
      ),
    );
  }
}

class _SuperpowerGateBadge extends StatelessWidget {
  const _SuperpowerGateBadge({required this.status});

  final RuntimeSuperpowerStatus status;

  @override
  Widget build(BuildContext context) {
    final mobile = _isMobileLayout(context);
    final horizontalPadding = mobile ? 10.0 : 8.0;
    final verticalPadding = mobile ? 6.0 : 3.0;
    final iconSize = mobile ? 14.0 : 12.0;
    final fontSize = mobile ? 12.0 : 11.0;
    return Tooltip(
      message: status.nextRequired.trim().isEmpty
          ? status.label
          : '${status.label}\nNext: ${status.nextRequired}',
      child: Container(
        padding: EdgeInsets.symmetric(
          horizontal: horizontalPadding,
          vertical: verticalPadding,
        ),
        decoration: BoxDecoration(
          color: const Color(0x1ff0d35a),
          borderRadius: BorderRadius.circular(999),
          border: Border.all(color: const Color(0x55f0d35a)),
        ),
        child: Row(
          mainAxisSize: MainAxisSize.min,
          children: [
            Icon(
              status.blocked ? Icons.lock_outline : Icons.bolt_outlined,
              size: iconSize,
              color: _yellow,
            ),
            SizedBox(width: mobile ? 6 : 5),
            Text(
              status.label,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: TextStyle(
                color: _yellow,
                fontSize: fontSize,
                fontWeight: _appStrongFontWeight,
              ),
            ),
          ],
        ),
      ),
    );
  }
}

class _HeaderIconButton extends StatelessWidget {
  const _HeaderIconButton({
    required this.tooltip,
    required this.icon,
    required this.onPressed,
    this.selected = false,
  });

  final String tooltip;
  final IconData icon;
  final VoidCallback onPressed;
  final bool selected;

  @override
  Widget build(BuildContext context) {
    final mobile = _isMobileLayout(context);
    final size = mobile ? 30.0 : 24.0;
    final iconSize = mobile ? 18.0 : 15.0;
    final radius = mobile ? 10.0 : 8.0;
    return Tooltip(
      message: tooltip,
      child: Listener(
        behavior: HitTestBehavior.opaque,
        onPointerUp: (_) => onPressed(),
        child: Container(
          width: size,
          height: size,
          decoration: BoxDecoration(
            color: selected ? const Color(0x1ff0d35a) : Colors.transparent,
            borderRadius: BorderRadius.circular(radius),
          ),
          child: Icon(icon, size: iconSize, color: selected ? _yellow : _muted),
        ),
      ),
    );
  }
}

class _ServerStatusIndicator extends StatelessWidget {
  const _ServerStatusIndicator({
    required this.online,
    required this.detail,
    required this.onPressed,
  });

  final bool online;
  final String detail;
  final VoidCallback onPressed;

  @override
  Widget build(BuildContext context) {
    final color = online ? _green : _red;
    final label = online ? 'Server online' : 'Server offline';
    final message = detail.trim().isEmpty ? label : '$label\n$detail';
    final mobile = _isMobileLayout(context);
    final size = mobile ? 30.0 : 24.0;
    final dotSize = mobile ? 12.0 : 8.0;
    final radius = mobile ? 10.0 : 8.0;
    return Tooltip(
      message: message,
      child: Listener(
        behavior: HitTestBehavior.opaque,
        onPointerUp: (_) => onPressed(),
        child: Container(
          width: size,
          height: size,
          decoration: BoxDecoration(
            color: online ? const Color(0x1683d982) : const Color(0x16ff6b8a),
            borderRadius: BorderRadius.circular(radius),
          ),
          child: Icon(Icons.circle, size: dotSize, color: color),
        ),
      ),
    );
  }
}

class _CommitButton extends StatelessWidget {
  const _CommitButton({
    required this.onPrepareCommit,
    required this.onRunGitAction,
  });

  final VoidCallback onPrepareCommit;
  final ValueChanged<RuntimeGitAction> onRunGitAction;

  @override
  Widget build(BuildContext context) {
    final mobile = _isMobileLayout(context);
    final height = mobile ? 30.0 : 24.0;
    final horizontalPadding = mobile ? 12.0 : 9.0;
    final iconSize = mobile ? 16.0 : 13.0;
    final chevronSize = mobile ? 15.0 : 12.0;
    return PopupMenuButton<_CommitMenuAction>(
      tooltip: 'Git actions',
      color: _surface,
      elevation: 8,
      shape: RoundedRectangleBorder(
        borderRadius: BorderRadius.circular(12),
        side: const BorderSide(color: _line),
      ),
      onSelected: (action) {
        switch (action) {
          case _CommitMenuAction.prepare:
            onPrepareCommit();
            break;
          case _CommitMenuAction.autoCommit:
            onRunGitAction(RuntimeGitAction.commit);
            break;
          case _CommitMenuAction.push:
            onRunGitAction(RuntimeGitAction.push);
            break;
          case _CommitMenuAction.mergeDefault:
            onRunGitAction(RuntimeGitAction.mergeDefault);
            break;
          case _CommitMenuAction.createTag:
            onRunGitAction(RuntimeGitAction.createTag);
            break;
        }
      },
      itemBuilder: (context) => const [
        PopupMenuItem(
          value: _CommitMenuAction.prepare,
          child: _CommitMenuItem(
            icon: Icons.rate_review_outlined,
            title: 'Prepare commit summary',
            subtitle: 'Ask TasteCode to review changes first',
          ),
        ),
        PopupMenuDivider(),
        PopupMenuItem(
          value: _CommitMenuAction.autoCommit,
          child: _CommitMenuItem(
            icon: Icons.auto_fix_high_outlined,
            title: 'Auto generate commit',
            subtitle: 'Stage all changes and commit with a generated message',
          ),
        ),
        PopupMenuItem(
          value: _CommitMenuAction.push,
          child: _CommitMenuItem(
            icon: Icons.cloud_upload_outlined,
            title: 'Push code to cloud',
            subtitle: 'Push current branch and set upstream if needed',
          ),
        ),
        PopupMenuItem(
          value: _CommitMenuAction.mergeDefault,
          child: _CommitMenuItem(
            icon: Icons.merge_type_outlined,
            title: 'Merge default branch',
            subtitle: 'Fetch then merge origin default into this branch',
          ),
        ),
        PopupMenuItem(
          value: _CommitMenuAction.createTag,
          child: _CommitMenuItem(
            icon: Icons.sell_outlined,
            title: 'Create new tag',
            subtitle: 'Create an annotated release tag at HEAD',
          ),
        ),
      ],
      child: Container(
        height: height,
        padding: EdgeInsets.symmetric(horizontal: horizontalPadding),
        decoration: BoxDecoration(
          color: _surface,
          borderRadius: BorderRadius.circular(10),
          border: Border.all(color: _line),
        ),
        child: Row(
          mainAxisSize: MainAxisSize.min,
          children: [
            Icon(Icons.tune, size: iconSize, color: _text),
            SizedBox(width: mobile ? 7 : 5),
            const Text(
              'Commit',
              style: TextStyle(color: _text, fontWeight: _appFontWeight),
            ),
            SizedBox(width: mobile ? 4 : 3),
            Icon(Icons.expand_more, size: chevronSize, color: _muted),
          ],
        ),
      ),
    );
  }
}

enum _CommitMenuAction { prepare, autoCommit, push, mergeDefault, createTag }

class _CommitMenuItem extends StatelessWidget {
  const _CommitMenuItem({
    required this.icon,
    required this.title,
    required this.subtitle,
  });

  final IconData icon;
  final String title;
  final String subtitle;

  @override
  Widget build(BuildContext context) {
    return SizedBox(
      width: 270,
      child: Row(
        children: [
          Icon(icon, size: 18, color: _yellow),
          const SizedBox(width: 10),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              mainAxisSize: MainAxisSize.min,
              children: [
                Text(
                  title,
                  style: const TextStyle(color: _text, fontSize: 13),
                ),
                const SizedBox(height: 2),
                Text(
                  subtitle,
                  style: const TextStyle(color: _muted, fontSize: 11),
                ),
              ],
            ),
          ),
        ],
      ),
    );
  }
}

class _DiffBadge extends StatelessWidget {
  const _DiffBadge({required this.totals});

  final _DiffTotals totals;

  @override
  Widget build(BuildContext context) {
    final mobile = _isMobileLayout(context);
    final height = mobile ? 30.0 : 24.0;
    final horizontalPadding = mobile ? 10.0 : 8.0;
    final iconSize = mobile ? 16.0 : 13.0;
    return Container(
      height: height,
      padding: EdgeInsets.symmetric(horizontal: horizontalPadding),
      decoration: BoxDecoration(
        color: _softGrey,
        borderRadius: BorderRadius.circular(mobile ? 10 : 8),
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          Text(
            '+${totals.added}',
            style: const TextStyle(color: _green, fontWeight: _appFontWeight),
          ),
          const SizedBox(width: 4),
          Text(
            '-${totals.removed}',
            style: const TextStyle(color: _red, fontWeight: _appFontWeight),
          ),
          SizedBox(width: mobile ? 7 : 5),
          Icon(Icons.vertical_split_outlined, size: iconSize, color: _muted),
        ],
      ),
    );
  }
}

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
                        padding: const EdgeInsets.symmetric(
                            horizontal: 16, vertical: 10),
                        decoration: BoxDecoration(
                          color: _softGrey,
                          borderRadius: BorderRadius.circular(14),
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
          padding: const EdgeInsets.symmetric(vertical: 18),
          decoration: const BoxDecoration(
            border: Border(bottom: BorderSide(color: _line)),
          ),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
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
                const SizedBox(height: 10),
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
                const SizedBox(height: 12),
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
            ],
          ),
        ),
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

class _WorkforceProgressBlock extends StatefulWidget {
  const _WorkforceProgressBlock({required this.workforce});

  final RuntimeWorkforce workforce;

  @override
  State<_WorkforceProgressBlock> createState() =>
      _WorkforceProgressBlockState();
}

class _WorkforceProgressBlockState extends State<_WorkforceProgressBlock> {
  bool _expanded = false;

  @override
  Widget build(BuildContext context) {
    final agents = _workforceAgentLines(widget.workforce);
    final counts = _WorkforceCounts.fromWorkforce(widget.workforce);
    final runningAgents = agents
        .where((agent) => isActiveWorkforceStatus(agent.agent.status))
        .toList(growable: false);
    final failed = counts.failed > 0;
    final running =
        runningAgents.isNotEmpty || widget.workforce.hasActiveAgents;
    final titleColor = failed
        ? _red
        : running
            ? _toolRunningText
            : _toolDoneText;
    final statusColor = failed
        ? _red
        : running
            ? _toolRunningText
            : _green;
    final headline = runningAgents.isNotEmpty
        ? '${runningAgents.first.agent.displayName} running'
        : failed
            ? '${counts.failed} failed'
            : '${counts.done}/${math.max(1, counts.total)} done';
    final meta = _workforceProgressMeta(widget.workforce, agents, counts);
    final hasDetails = agents.isNotEmpty || widget.workforce.teams.isNotEmpty;
    return AnimatedContainer(
      duration: const Duration(milliseconds: 180),
      curve: Curves.easeOutCubic,
      width: double.infinity,
      padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 6),
      decoration: const BoxDecoration(color: Colors.transparent),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          InkWell(
            onTap: hasDetails
                ? () {
                    setState(() {
                      _expanded = !_expanded;
                    });
                  }
                : null,
            borderRadius: BorderRadius.circular(6),
            child: Row(
              children: [
                Icon(
                  Icons.groups_2_outlined,
                  size: 16,
                  color: titleColor,
                ),
                const SizedBox(width: 8),
                Expanded(
                  child: running
                      ? _RunningToolRevealText(
                          headline,
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: TextStyle(
                            fontSize: _responsiveToolCallFontSize(context),
                            fontWeight: _appFontWeight,
                            letterSpacing: 0,
                          ),
                        )
                      : Text(
                          headline,
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: TextStyle(
                            color: titleColor,
                            fontSize: _responsiveToolCallFontSize(context),
                            fontWeight: _appFontWeight,
                          ),
                        ),
                ),
                if (meta.isNotEmpty) ...[
                  const SizedBox(width: 8),
                  Flexible(
                    child: Text(
                      meta,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: TextStyle(
                        color: _muted,
                        fontSize: _responsiveToolCallFontSize(context),
                      ),
                    ),
                  ),
                ],
                if (hasDetails) ...[
                  const SizedBox(width: 4),
                  Icon(
                    _expanded
                        ? Icons.keyboard_arrow_up
                        : Icons.keyboard_arrow_down,
                    size: 16,
                    color: _muted,
                  ),
                ],
                const SizedBox(width: 8),
                _ToolStatusIndicator(
                  text: failed
                      ? 'failed'
                      : running
                          ? 'running'
                          : 'done',
                  success: !failed && !running,
                  color: statusColor,
                ),
              ],
            ),
          ),
          if (_expanded) ...[
            const SizedBox(height: 8),
            for (final team in widget.workforce.teams)
              _WorkforceTeamLine(team: team),
            for (final agent in agents)
              _WorkforceAgentLineView(
                key: ValueKey(
                    '${agent.teamName}:${agent.agent.agentId}:${agent.agent.conversation.length}'),
                line: agent,
              ),
          ],
        ],
      ),
    );
  }
}

class _WorkforceTeamLine extends StatelessWidget {
  const _WorkforceTeamLine({required this.team});

  final RuntimeWorkforceTeam team;

  @override
  Widget build(BuildContext context) {
    final total = math.max(1, team.totalAgents);
    final completed = team.summary.completed.clamp(0, total);
    return Padding(
      padding: const EdgeInsets.only(bottom: 4),
      child: Row(
        children: [
          const SizedBox(width: 24),
          const Icon(Icons.account_tree_outlined, size: 13, color: _muted),
          const SizedBox(width: 7),
          Expanded(
            child: Text(
              team.displayName,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: const TextStyle(color: _muted, fontSize: 11),
            ),
          ),
          _WorkforceStatusPill(status: team.status),
          const SizedBox(width: 8),
          Text(
            '$completed/$total done',
            style: const TextStyle(color: _muted, fontSize: 11),
          ),
        ],
      ),
    );
  }
}

class _WorkforceAgentLine {
  const _WorkforceAgentLine({
    required this.agent,
    required this.teamName,
  });

  final RuntimeWorkforceAgent agent;
  final String teamName;
}

class _WorkforceAgentLineView extends StatefulWidget {
  const _WorkforceAgentLineView({super.key, required this.line});

  final _WorkforceAgentLine line;

  @override
  State<_WorkforceAgentLineView> createState() =>
      _WorkforceAgentLineViewState();
}

class _WorkforceAgentLineViewState extends State<_WorkforceAgentLineView> {
  bool _conversationExpanded = false;

  @override
  Widget build(BuildContext context) {
    final line = widget.line;
    final agent = line.agent;
    final color = workforceStatusColor(agent.status);
    final detail = _agentDetailText(line);
    final issue = _agentIssueText(agent);
    final latest = agent.conversation.isEmpty
        ? ''
        : agent.conversation.last.text.trim().replaceAll(RegExp(r'\s+'), ' ');
    final hasConversation = agent.conversation.isNotEmpty;
    return Padding(
      padding: const EdgeInsets.only(bottom: 4),
      child: Column(
        children: [
          InkWell(
            onTap: hasConversation
                ? () {
                    setState(() {
                      _conversationExpanded = !_conversationExpanded;
                    });
                  }
                : null,
            borderRadius: BorderRadius.circular(6),
            child: Row(
              children: [
                const SizedBox(width: 24),
                _AgentStatusDot(status: agent.status),
                const SizedBox(width: 7),
                Expanded(
                  child: Text(
                    agent.displayName,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: TextStyle(
                      color: isActiveWorkforceStatus(agent.status)
                          ? _toolRunningText
                          : color,
                      fontSize: _responsiveToolCallFontSize(context),
                      fontWeight: _appFontWeight,
                    ),
                  ),
                ),
                if (agent.activity.trim().isNotEmpty) ...[
                  const SizedBox(width: 8),
                  Flexible(
                    child: Text(
                      agent.activity.trim(),
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: TextStyle(
                        color: _muted,
                        fontSize: _responsiveToolCallFontSize(context),
                      ),
                    ),
                  ),
                ],
                if (hasConversation) ...[
                  const SizedBox(width: 4),
                  Icon(
                    _conversationExpanded
                        ? Icons.keyboard_arrow_up
                        : Icons.keyboard_arrow_down,
                    size: 15,
                    color: _muted,
                  ),
                ],
                const SizedBox(width: 8),
                _WorkforceStatusPill(status: agent.status),
              ],
            ),
          ),
          if (issue.isNotEmpty)
            Padding(
              padding: const EdgeInsets.only(left: 47, top: 2),
              child: Row(
                children: [
                  const Icon(Icons.error_outline, size: 12, color: _red),
                  const SizedBox(width: 5),
                  Expanded(
                    child: Text(
                      issue,
                      maxLines: 2,
                      overflow: TextOverflow.ellipsis,
                      style: const TextStyle(color: _red, fontSize: 10),
                    ),
                  ),
                ],
              ),
            ),
          if (_conversationExpanded && hasConversation) ...[
            const SizedBox(height: 4),
            Padding(
              padding: const EdgeInsets.only(left: 47),
              child: _AgentConversationTrace(lines: agent.conversation),
            ),
          ],
          if (detail.isNotEmpty || latest.isNotEmpty)
            Padding(
              padding: const EdgeInsets.only(left: 47, top: 2),
              child: Row(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  if (detail.isNotEmpty)
                    Flexible(
                      child: Text(
                        detail,
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: const TextStyle(color: _muted, fontSize: 10),
                      ),
                    ),
                  if (detail.isNotEmpty && latest.isNotEmpty)
                    const Text(
                      ' · ',
                      style: TextStyle(color: _muted, fontSize: 10),
                    ),
                  if (latest.isNotEmpty)
                    Expanded(
                      child: Text(
                        latest,
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: const TextStyle(color: _muted, fontSize: 10),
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

class _AgentConversationTrace extends StatelessWidget {
  const _AgentConversationTrace({required this.lines});

  final List<RuntimeWorkforceConversationLine> lines;

  @override
  Widget build(BuildContext context) {
    final hidden = math.max(0, lines.length - 8);
    final visible = lines.skip(hidden).toList(growable: false);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        for (final line in visible)
          Padding(
            padding: const EdgeInsets.only(bottom: 3),
            child: Row(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                SizedBox(
                  width: 42,
                  child: Text(
                    compactWorkforceRole(line.role),
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: TextStyle(
                      color: _workforceConversationRoleColor(line.role),
                      fontSize: 10,
                    ),
                  ),
                ),
                const SizedBox(width: 6),
                Expanded(
                  child: SelectableText(
                    line.text.trim().replaceAll(RegExp(r'\s+'), ' '),
                    style: TextStyle(
                      color: _workforceConversationTextColor(line.role),
                      fontSize: 10,
                      height: 1.25,
                    ),
                  ),
                ),
              ],
            ),
          ),
        if (hidden > 0)
          Text(
            '$hidden older messages hidden',
            style: const TextStyle(
              color: _muted,
              fontSize: 10,
              fontStyle: FontStyle.italic,
            ),
          ),
      ],
    );
  }
}

Color _workforceConversationRoleColor(String role) {
  switch (compactWorkforceRole(role)) {
    case 'err':
      return _red;
    case 'tool':
      return _yellow;
    default:
      return _blue;
  }
}

Color _workforceConversationTextColor(String role) {
  switch (compactWorkforceRole(role)) {
    case 'err':
      return _red;
    default:
      return _terminalText;
  }
}

List<_WorkforceAgentLine> _workforceAgentLines(RuntimeWorkforce workforce) {
  return [
    for (final team in workforce.teams)
      for (final agent in team.agents)
        _WorkforceAgentLine(agent: agent, teamName: team.displayName),
    for (final agent in workforce.agents)
      _WorkforceAgentLine(agent: agent, teamName: ''),
  ];
}

String _workforceProgressMeta(
  RuntimeWorkforce workforce,
  List<_WorkforceAgentLine> agents,
  _WorkforceCounts counts,
) {
  final activeNames = agents
      .where((line) => isActiveWorkforceStatus(line.agent.status))
      .map((line) => line.agent.displayName)
      .where((name) => name.trim().isNotEmpty)
      .take(2)
      .join(', ');
  final behavior = workforceBehaviorSnapshot(workforce);
  final parts = <String>[
    '${counts.total} agents',
    if (counts.running > 0) '${counts.running} running',
    if (counts.failed > 0) '${counts.failed} failed',
    if (behavior.isNotEmpty) behavior,
    if (activeNames.isNotEmpty && behavior.isEmpty) activeNames,
  ];
  return parts.join(' · ');
}

String _agentDetailText(_WorkforceAgentLine line) {
  final agent = line.agent;
  return [
    if (line.teamName.trim().isNotEmpty) line.teamName,
    agent.responsibility,
    if (agent.derivedState.trim().isNotEmpty &&
        normalizeWorkforceStatus(agent.derivedState) !=
            normalizeWorkforceStatus(agent.status))
      agent.derivedState,
    agent.model,
    agent.provider,
  ].where((value) => value.trim().isNotEmpty).join(' · ');
}

String _agentIssueText(RuntimeWorkforceAgent agent) {
  if (agent.error.trim().isNotEmpty) {
    return agent.error.trim();
  }
  if (agent.blocker.trim().isNotEmpty) {
    return agent.blocker.trim();
  }
  return '';
}

class _WorkforceCounts {
  const _WorkforceCounts({
    required this.total,
    required this.running,
    required this.done,
    required this.failed,
  });

  final int total;
  final int running;
  final int done;
  final int failed;

  factory _WorkforceCounts.fromWorkforce(RuntimeWorkforce workforce) {
    final agents = _workforceAgentLines(workforce);
    var running = 0;
    var done = 0;
    var failed = 0;
    for (final line in agents) {
      final status = normalizeWorkforceStatus(line.agent.status);
      if (_agentIssueText(line.agent).isNotEmpty) {
        failed++;
      } else if (isActiveWorkforceStatus(status)) {
        running++;
      } else if (status == 'failed' || status == 'error') {
        failed++;
      } else if (status == 'completed' ||
          status == 'complete' ||
          status == 'done') {
        done++;
      }
    }
    if (agents.isEmpty) {
      for (final team in workforce.teams) {
        running += team.summary.running;
        done += team.summary.completed;
        failed += team.summary.failed;
      }
    }
    return _WorkforceCounts(
      total: math.max(workforce.totalAgents, agents.length),
      running: running,
      done: done,
      failed: failed,
    );
  }
}

class _WorkforceStatusPill extends StatelessWidget {
  const _WorkforceStatusPill({required this.status});

  final String status;

  @override
  Widget build(BuildContext context) {
    final normalized = normalizeWorkforceStatus(status);
    final color = workforceStatusColor(normalized);
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 7, vertical: 3),
      decoration: BoxDecoration(
        color: color.withValues(alpha: 0.12),
        borderRadius: BorderRadius.circular(999),
        border: Border.all(color: color.withValues(alpha: 0.35)),
      ),
      child: Text(
        normalized.isEmpty ? 'unknown' : normalized,
        maxLines: 1,
        overflow: TextOverflow.ellipsis,
        style: TextStyle(color: color, fontSize: 10),
      ),
    );
  }
}

class _AgentStatusDot extends StatelessWidget {
  const _AgentStatusDot({required this.status});

  final String status;

  @override
  Widget build(BuildContext context) {
    return isActiveWorkforceStatus(status)
        ? const _WorkingPulse(size: 12, color: _blue)
        : Container(
            width: 8,
            height: 8,
            decoration: BoxDecoration(
              color: workforceStatusColor(status),
              shape: BoxShape.circle,
            ),
          );
  }
}

Color workforceStatusColor(String status) {
  switch (normalizeWorkforceStatus(status)) {
    case 'completed':
    case 'complete':
    case 'done':
      return _green;
    case 'failed':
    case 'error':
      return _red;
    case 'running':
    case 'working':
    case 'in_progress':
    case 'active':
      return _blue;
    case 'queued':
    case 'pending':
    case 'waiting':
    case 'created':
      return _yellow;
    default:
      return _muted;
  }
}

String compactWorkforceRole(String role) {
  switch (role.trim().toLowerCase()) {
    case 'assistant':
      return 'asst';
    case 'user':
    case 'tool':
    case 'system':
      return role.trim().toLowerCase();
    case 'error':
      return 'err';
    case '':
      return 'msg';
    default:
      return previewText(role.trim().toLowerCase(), max: 6);
  }
}

class _ArtifactLinkWrap extends StatelessWidget {
  const _ArtifactLinkWrap({
    required this.links,
    required this.onShowArtifactInReview,
    required this.onOpenBrowserTarget,
    required this.onOpenArtifact,
  });

  final List<ArtifactFileLink> links;
  final ValueChanged<String> onShowArtifactInReview;
  final ValueChanged<String> onOpenBrowserTarget;
  final Future<void> Function(String path, ArtifactOpenAction action)
      onOpenArtifact;

  @override
  Widget build(BuildContext context) {
    if (links.isEmpty) {
      return const SizedBox.shrink();
    }
    final visibleLinks = links.take(10).toList(growable: false);
    final imageLinks =
        visibleLinks.where(_artifactLinkIsImage).toList(growable: false);
    final fileLinks = visibleLinks
        .where((link) => !_artifactLinkIsImage(link))
        .toList(growable: false);
    return Container(
      width: double.infinity,
      padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 8),
      decoration: BoxDecoration(
        color: const Color(0x0df0d35a),
        borderRadius: BorderRadius.circular(8),
        border: Border.all(color: const Color(0x22f0d35a)),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          if (imageLinks.isNotEmpty) ...[
            SingleChildScrollView(
              scrollDirection: Axis.horizontal,
              child: Row(
                children: [
                  for (var index = 0; index < imageLinks.length; index++) ...[
                    _ToolImageAssetCard(
                      imageRef: _ToolImageAssetRef(
                        path: imageLinks[index].absolutePath,
                        url: '',
                      ),
                      runtimeBaseUrl: '',
                      labelOverride: imageLinks[index].displayPath,
                      compact: true,
                      onOpenArtifact: onOpenArtifact,
                    ),
                    if (index != imageLinks.length - 1)
                      const SizedBox(width: 8),
                  ],
                ],
              ),
            ),
            if (fileLinks.isNotEmpty) const SizedBox(height: 8),
          ],
          for (var index = 0; index < fileLinks.length; index++) ...[
            _ArtifactLinkChip(
              link: fileLinks[index],
              onShowArtifactInReview: onShowArtifactInReview,
              onOpenBrowserTarget: onOpenBrowserTarget,
              onOpenArtifact: onOpenArtifact,
            ),
            if (index != fileLinks.length - 1) const SizedBox(height: 4),
          ],
        ],
      ),
    );
  }
}

bool _artifactLinkIsImage(ArtifactFileLink link) {
  return isImageAttachmentPath(link.absolutePath) ||
      isImageAttachmentPath(link.reviewPath) ||
      isImageAttachmentPath(link.displayPath);
}

class _ArtifactLinkChip extends StatelessWidget {
  const _ArtifactLinkChip({
    required this.link,
    required this.onShowArtifactInReview,
    required this.onOpenBrowserTarget,
    required this.onOpenArtifact,
  });

  final ArtifactFileLink link;
  final ValueChanged<String> onShowArtifactInReview;
  final ValueChanged<String> onOpenBrowserTarget;
  final Future<void> Function(String path, ArtifactOpenAction action)
      onOpenArtifact;

  @override
  Widget build(BuildContext context) {
    return GestureDetector(
      behavior: HitTestBehavior.opaque,
      onTap: () => onShowArtifactInReview(link.reviewPath),
      onSecondaryTapDown: (details) => showArtifactLinkMenu(
        context,
        details.globalPosition,
        link,
        onOpenArtifact,
      ),
      child: MouseRegion(
        cursor: SystemMouseCursors.click,
        child: Tooltip(
          message: 'Left click to review, right click for actions',
          child: Padding(
            padding: const EdgeInsets.symmetric(horizontal: 2, vertical: 4),
            child: Row(
              children: [
                const Icon(
                  Icons.insert_drive_file_outlined,
                  size: 13,
                  color: _text,
                ),
                const SizedBox(width: 8),
                Expanded(
                  child: Text(
                    link.displayPath,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: const TextStyle(
                      color: _text,
                      fontSize: 12,
                      fontWeight: _appFontWeight,
                    ),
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

class _InlineArtifactFileLink extends StatelessWidget {
  const _InlineArtifactFileLink({
    required this.link,
    required this.onShowArtifactInReview,
    required this.onOpenBrowserTarget,
    required this.onOpenArtifact,
    this.color = _blue,
    this.fontSize = 12,
  });

  final ArtifactFileLink link;
  final ValueChanged<String> onShowArtifactInReview;
  final ValueChanged<String> onOpenBrowserTarget;
  final Future<void> Function(String path, ArtifactOpenAction action)
      onOpenArtifact;
  final Color color;
  final double fontSize;

  @override
  Widget build(BuildContext context) {
    return GestureDetector(
      behavior: HitTestBehavior.opaque,
      onTap: () => onShowArtifactInReview(link.reviewPath),
      onSecondaryTapDown: (details) => showArtifactLinkMenu(
        context,
        details.globalPosition,
        link,
        onOpenArtifact,
      ),
      child: MouseRegion(
        cursor: SystemMouseCursors.click,
        child: Text(
          link.displayPath,
          maxLines: 1,
          overflow: TextOverflow.ellipsis,
          style: TextStyle(
            color: color,
            fontSize: fontSize,
            fontWeight: _appFontWeight,
            decoration: TextDecoration.underline,
            decorationColor: color,
          ),
        ),
      ),
    );
  }
}

class _AnimatedDots extends StatefulWidget {
  const _AnimatedDots({required this.color});

  final Color color;

  @override
  State<_AnimatedDots> createState() => _AnimatedDotsState();
}

class _AnimatedDotsState extends State<_AnimatedDots>
    with SingleTickerProviderStateMixin {
  late final AnimationController _controller;

  @override
  void initState() {
    super.initState();
    _controller = AnimationController(
      vsync: this,
      duration: const Duration(milliseconds: 900),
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
      builder: (context, _) {
        return Row(
          mainAxisSize: MainAxisSize.min,
          children: [
            for (var index = 0; index < 3; index++)
              Opacity(
                opacity: _dotOpacity(index),
                child: Container(
                  width: 4,
                  height: 4,
                  margin: EdgeInsets.only(right: index == 2 ? 0 : 4),
                  decoration: BoxDecoration(
                    color: widget.color,
                    shape: BoxShape.circle,
                  ),
                ),
              ),
          ],
        );
      },
    );
  }

  double _dotOpacity(int index) {
    final shifted = (_controller.value + (index * 0.18)) % 1.0;
    if (shifted < 0.5) {
      return 0.3 + shifted * 1.4;
    }
    return 1.0 - ((shifted - 0.5) * 1.2).clamp(0.0, 0.7);
  }
}

class _WorkingPulse extends StatefulWidget {
  const _WorkingPulse({
    required this.size,
    required this.color,
  });

  final double size;
  final Color color;

  @override
  State<_WorkingPulse> createState() => _WorkingPulseState();
}

class _WorkingPulseState extends State<_WorkingPulse>
    with SingleTickerProviderStateMixin {
  late final AnimationController _controller;

  @override
  void initState() {
    super.initState();
    _controller = AnimationController(
      vsync: this,
      duration: const Duration(milliseconds: 1050),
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
      builder: (context, _) {
        final scale = 0.72 + (_controller.value * 0.28);
        final haloOpacity = 0.08 + (_controller.value * 0.22);
        return SizedBox(
          width: widget.size,
          height: widget.size,
          child: Stack(
            alignment: Alignment.center,
            children: [
              Transform.scale(
                scale: scale,
                child: Container(
                  width: widget.size,
                  height: widget.size,
                  decoration: BoxDecoration(
                    color: widget.color.withValues(alpha: haloOpacity),
                    shape: BoxShape.circle,
                  ),
                ),
              ),
              Container(
                width: widget.size * 0.48,
                height: widget.size * 0.48,
                decoration: BoxDecoration(
                  color: widget.color,
                  shape: BoxShape.circle,
                ),
              ),
            ],
          ),
        );
      },
    );
  }
}

List<Widget> _buildConversationElementWidgets(
  List<ConversationElement> elements, {
  required Future<void> Function(RuntimeAsk ask, String answer) onAnswerAsk,
  required VoidCallback onStopTurn,
  required bool selectableText,
  required String workspacePath,
  required String runtimeBaseUrl,
  required ValueChanged<String> onShowArtifactInReview,
  required ValueChanged<String> onOpenBrowserTarget,
  required Future<void> Function(String path, ArtifactOpenAction action)
      onOpenArtifact,
  required bool isLatestAssistant,
  String assistantText = '',
  TurnToolSummary? turnSummary,
  TurnChangeSummaryControls? turnChangeControls,
}) {
  final widgets = <Widget>[];
  final toolBuffer = <RuntimeTool>[];
  final toolLoopCount = _conversationToolLoopCount(elements);
  var blockIndex = 0;

  void addGap() {
    if (widgets.isNotEmpty) {
      widgets.add(const SizedBox(height: 12));
    }
  }

  void addAnimatedBlock(Widget child, String keySuffix) {
    widgets.add(_ConversationEntrance(
      key: ValueKey('conversation-block-${blockIndex++}-$keySuffix'),
      child: child,
    ));
  }

  void flushTools() {
    if (toolBuffer.isEmpty) {
      return;
    }
    final tools = List<RuntimeTool>.unmodifiable(toolBuffer);
    final display = buildTurnActivitySummaryDisplay(
      tools: tools,
      summary: toolLoopCount == 1 ? turnSummary : null,
      workspacePath: workspacePath,
    );
    if (!display.hasActivity) {
      toolBuffer.clear();
      return;
    }
    addGap();
    addAnimatedBlock(
      _TurnActivitySummary(
        display: display,
        onStopRunningTool: onStopTurn,
        turnChangeControls: toolLoopCount == 1 ? turnChangeControls : null,
        workspacePath: workspacePath,
        runtimeBaseUrl: runtimeBaseUrl,
        onShowArtifactInReview: onShowArtifactInReview,
        onOpenBrowserTarget: onOpenBrowserTarget,
        onOpenArtifact: onOpenArtifact,
      ),
      'tools',
    );
    toolBuffer.clear();
  }

  for (final element in elements) {
    switch (element.kind) {
      case ConversationElementKind.text:
        flushTools();
        final text = element.text;
        if (text.trim().isEmpty) {
          continue;
        }
        addGap();
        addAnimatedBlock(
          _AssistantTextBlock(
            text: text,
            selectable: selectableText,
            workspacePath: workspacePath,
            onShowArtifactInReview: onShowArtifactInReview,
            onOpenBrowserTarget: onOpenBrowserTarget,
            onOpenArtifact: onOpenArtifact,
          ),
          'text',
        );
        break;
      case ConversationElementKind.tool:
        final tool = element.tool;
        if (tool != null) {
          toolBuffer.add(tool);
        }
        break;
      case ConversationElementKind.ask:
        flushTools();
        final ask = element.ask;
        if (ask != null) {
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
  flushTools();
  return widgets;
}

int _conversationToolLoopCount(List<ConversationElement> elements) {
  var count = 0;
  var inToolLoop = false;
  for (final element in elements) {
    if (element.kind == ConversationElementKind.tool && element.tool != null) {
      if (!inToolLoop) {
        count++;
        inToolLoop = true;
      }
      continue;
    }
    inToolLoop = false;
  }
  return count;
}

class _AssistantTextBlock extends StatelessWidget {
  const _AssistantTextBlock({
    required this.text,
    required this.selectable,
    required this.workspacePath,
    required this.onShowArtifactInReview,
    required this.onOpenBrowserTarget,
    required this.onOpenArtifact,
  });

  final String text;
  final bool selectable;
  final String workspacePath;
  final ValueChanged<String> onShowArtifactInReview;
  final ValueChanged<String> onOpenBrowserTarget;
  final Future<void> Function(String path, ArtifactOpenAction action)
      onOpenArtifact;

  static const _style = TextStyle(
    color: _conversationText,
    fontWeight: _conversationFontWeight,
    height: 1.55,
    fontSize: _assistantBodyFontSize,
  );

  @override
  Widget build(BuildContext context) {
    final artifactLinks = selectable
        ? extractArtifactFileLinks(text, workspacePath)
        : const <ArtifactFileLink>[];
    Widget body;
    if (selectable) {
      body = _AssistantMarkdownBlock(
        text: text,
        selectable: true,
        baseStyle: _style,
        workspacePath: workspacePath,
        onShowArtifactInReview: onShowArtifactInReview,
        onOpenBrowserTarget: onOpenBrowserTarget,
        onOpenArtifact: onOpenArtifact,
      );
    } else if (_assistantTextLooksMarkdown(text)) {
      body = _StreamingAssistantMarkdownBlock(
        text: text,
        baseStyle: _style,
        workspacePath: workspacePath,
        onShowArtifactInReview: onShowArtifactInReview,
        onOpenBrowserTarget: onOpenBrowserTarget,
        onOpenArtifact: onOpenArtifact,
      );
    } else {
      body = _StreamingAssistantText(text: text, style: _style);
    }
    if (artifactLinks.isEmpty) {
      return RepaintBoundary(child: body);
    }
    return RepaintBoundary(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          body,
          const SizedBox(height: 8),
          _ArtifactLinkWrap(
            links: artifactLinks,
            onShowArtifactInReview: onShowArtifactInReview,
            onOpenBrowserTarget: onOpenBrowserTarget,
            onOpenArtifact: onOpenArtifact,
          ),
        ],
      ),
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
    return MarkdownBody(
      data: linkifyBareHttpUrlsForMarkdown(text),
      selectable: selectable,
      softLineBreak: true,
      fitContent: false,
      styleSheet: _assistantMarkdownStyleSheet(context, baseStyle),
      syntaxHighlighter: _TasteCodeMarkdownSyntaxHighlighter(),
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

class _StreamingAssistantMarkdownBlock extends StatefulWidget {
  const _StreamingAssistantMarkdownBlock({
    required this.text,
    required this.baseStyle,
    required this.workspacePath,
    required this.onShowArtifactInReview,
    required this.onOpenBrowserTarget,
    required this.onOpenArtifact,
  });

  final String text;
  final TextStyle baseStyle;
  final String workspacePath;
  final ValueChanged<String> onShowArtifactInReview;
  final ValueChanged<String> onOpenBrowserTarget;
  final Future<void> Function(String path, ArtifactOpenAction action)
      onOpenArtifact;

  @override
  State<_StreamingAssistantMarkdownBlock> createState() =>
      _StreamingAssistantMarkdownBlockState();
}

class _StreamingAssistantMarkdownBlockState
    extends State<_StreamingAssistantMarkdownBlock> {
  var _generation = 0;
  var _previousLength = 0;

  @override
  void initState() {
    super.initState();
    _previousLength = widget.text.length;
  }

  @override
  void didUpdateWidget(covariant _StreamingAssistantMarkdownBlock oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (widget.text.length < _previousLength) {
      _generation++;
    }
    _previousLength = widget.text.length;
  }

  @override
  Widget build(BuildContext context) {
    final sections = _streamingTextSections(widget.text);
    if (sections.isEmpty) {
      return const SizedBox.shrink();
    }
    final styleSheet = _assistantMarkdownStyleSheet(context, widget.baseStyle);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      mainAxisSize: MainAxisSize.min,
      children: [
        for (var index = 0; index < sections.length; index++)
          _StreamingRevealSection(
            key: ValueKey('stream-md-section-$_generation-$index'),
            delay: _streamingSectionDelay(index),
            child: MarkdownBody(
              data: linkifyBareHttpUrlsForMarkdown(sections[index]),
              selectable: false,
              softLineBreak: true,
              fitContent: false,
              styleSheet: styleSheet,
              syntaxHighlighter: _TasteCodeMarkdownSyntaxHighlighter(),
              imageBuilder: (uri, title, alt) => _AssistantMarkdownImagePreview(
                uri: uri,
                title: title,
                alt: alt,
                workspacePath: widget.workspacePath,
                onOpenArtifact: widget.onOpenArtifact,
              ),
              onTapLink: (_, href, __) => _handleMarkdownHref(
                href,
                workspacePath: widget.workspacePath,
                onShowArtifactInReview: widget.onShowArtifactInReview,
                onOpenBrowserTarget: widget.onOpenBrowserTarget,
              ),
            ),
          ),
      ],
    );
  }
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
  final urlPattern = RegExp(r'''https?://[^\s<>()\[\]{}"']+''');
  var index = 0;
  for (final match in urlPattern.allMatches(line)) {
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
  while (url.isNotEmpty && RegExp(r'[.,!?;:]').hasMatch(url[url.length - 1])) {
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

MarkdownStyleSheet _assistantMarkdownStyleSheet(
  BuildContext context,
  TextStyle baseStyle,
) {
  final body = baseStyle.copyWith(
    color: _conversationText,
    fontWeight: _conversationFontWeight,
    fontSize: _assistantBodyFontSize,
  );
  final compact = body.copyWith(fontSize: 13);
  final code = body.copyWith(
    color: const Color(0xfff7f2d4),
    fontFamily: 'Menlo',
    fontSize: 12,
    height: 1.45,
    backgroundColor: const Color(0x00000000),
  );

  return MarkdownStyleSheet.fromTheme(Theme.of(context)).copyWith(
    p: body,
    pPadding: const EdgeInsets.only(bottom: 7),
    a: body.copyWith(color: _blue, decoration: TextDecoration.underline),
    em: body.copyWith(color: _muted, fontStyle: FontStyle.italic),
    strong: body.copyWith(fontWeight: _appFontWeight, color: _conversationText),
    del: body.copyWith(
      color: _muted,
      decoration: TextDecoration.lineThrough,
    ),
    h1: body.copyWith(fontSize: 14, color: _yellow),
    h2: body.copyWith(fontSize: 14, color: _yellow),
    h3: body.copyWith(fontSize: 13, color: _conversationText),
    h4: body.copyWith(fontSize: 13, color: _conversationText),
    h5: compact,
    h6: compact.copyWith(color: _muted),
    h1Padding: const EdgeInsets.only(top: 4, bottom: 8),
    h2Padding: const EdgeInsets.only(top: 4, bottom: 7),
    h3Padding: const EdgeInsets.only(top: 2, bottom: 6),
    h4Padding: const EdgeInsets.only(top: 2, bottom: 5),
    h5Padding: const EdgeInsets.only(bottom: 5),
    h6Padding: const EdgeInsets.only(bottom: 5),
    code: code,
    codeblockPadding: const EdgeInsets.all(10),
    codeblockDecoration: BoxDecoration(
      color: const Color(0xff11151d),
      borderRadius: BorderRadius.circular(7),
      border: Border.all(color: const Color(0x553b4352)),
    ),
    blockquote: body.copyWith(color: _muted),
    blockquotePadding: const EdgeInsets.fromLTRB(10, 8, 10, 8),
    blockquoteDecoration: BoxDecoration(
      color: const Color(0x12ffffff),
      border: const Border(left: BorderSide(color: _yellow, width: 2)),
      borderRadius: BorderRadius.circular(6),
    ),
    listBullet: body.copyWith(color: _yellow),
    listIndent: 20,
    listBulletPadding: const EdgeInsets.only(right: 6),
    checkbox: body.copyWith(color: _yellow),
    tableHead: compact.copyWith(color: _yellow),
    tableBody: compact,
    tableBorder: TableBorder.all(color: const Color(0x553b4352)),
    tableCellsPadding: const EdgeInsets.symmetric(horizontal: 8, vertical: 6),
    tableHeadCellsPadding:
        const EdgeInsets.symmetric(horizontal: 8, vertical: 6),
    tableCellsDecoration: const BoxDecoration(color: Color(0x0cffffff)),
    tableHeadCellsDecoration: const BoxDecoration(color: Color(0x18f0d35a)),
    horizontalRuleDecoration: const BoxDecoration(
      border: Border(top: BorderSide(color: _line)),
    ),
    blockSpacing: 7,
  );
}

class _TasteCodeMarkdownSyntaxHighlighter extends SyntaxHighlighter {
  static const _base = TextStyle(
    color: _conversationText,
    fontFamily: 'Menlo',
    fontSize: 12,
    height: 1.45,
    fontWeight: _conversationFontWeight,
  );

  @override
  TextSpan format(String source) {
    return TextSpan(
      style: _base,
      children: _diffCodeSpans(source),
    );
  }
}

bool _assistantTextLooksMarkdown(String text) {
  final value = text.trim();
  if (value.isEmpty) {
    return false;
  }
  if (value.contains('```') || value.contains('\n    ')) {
    return true;
  }
  final patterns = [
    RegExp(r'(^|\n)#{1,6}\s+\S'),
    RegExp(r'(^|\n)\s*[-*+]\s+\S'),
    RegExp(r'(^|\n)\s*\d+\.\s+\S'),
    RegExp(r'(^|\n)>\s+\S'),
    RegExp(r'\[[^\]]+\]\([^)]+\)'),
    RegExp(r'`[^`\n]+`'),
    RegExp(r'\*\*[^*\n]+\*\*|__[^_\n]+__'),
    RegExp(r'(^|\n)\|.+\|'),
  ];
  return patterns.any((pattern) => pattern.hasMatch(value));
}

class _StreamingAssistantText extends StatefulWidget {
  const _StreamingAssistantText({
    required this.text,
    required this.style,
  });

  final String text;
  final TextStyle style;

  @override
  State<_StreamingAssistantText> createState() =>
      _StreamingAssistantTextState();
}

class _StreamingAssistantTextState extends State<_StreamingAssistantText> {
  var _generation = 0;
  var _previousLength = 0;

  @override
  void initState() {
    super.initState();
    _previousLength = widget.text.length;
  }

  @override
  void didUpdateWidget(covariant _StreamingAssistantText oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (widget.text.length < _previousLength) {
      _generation++;
    }
    _previousLength = widget.text.length;
  }

  @override
  Widget build(BuildContext context) {
    final sections = _streamingTextSections(widget.text);
    if (sections.isEmpty) {
      return const SizedBox.shrink();
    }
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      mainAxisSize: MainAxisSize.min,
      children: [
        for (var index = 0; index < sections.length; index++)
          _StreamingRevealSection(
            key: ValueKey('stream-text-section-$_generation-$index'),
            delay: _streamingSectionDelay(index),
            child: Text(
              sections[index],
              style: widget.style,
              softWrap: true,
            ),
          ),
      ],
    );
  }
}

class _StreamingRevealSection extends StatefulWidget {
  const _StreamingRevealSection({
    super.key,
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

List<String> _streamingTextSections(String text) {
  if (text.isEmpty) {
    return const [];
  }
  final sections = <String>[];
  final buffer = StringBuffer();
  var insideCodeFence = false;

  for (final match in RegExp(r'[^\n]*(?:\n|$)').allMatches(text)) {
    final line = match.group(0) ?? '';
    if (line.isEmpty) {
      continue;
    }
    buffer.write(line);
    final content =
        line.endsWith('\n') ? line.substring(0, line.length - 1) : line;
    final trimmed = content.trimLeft();
    if (trimmed.startsWith('```') || trimmed.startsWith('~~~')) {
      insideCodeFence = !insideCodeFence;
    }
    if (!insideCodeFence && content.trim().isEmpty && buffer.isNotEmpty) {
      sections.add(buffer.toString());
      buffer.clear();
    }
  }

  if (buffer.isNotEmpty) {
    sections.add(buffer.toString());
  }
  return sections;
}

Duration _streamingSectionDelay(int index) {
  return Duration(milliseconds: math.min(index * 45, 140));
}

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
          width: 28,
          height: 28,
          child: Center(
            child: controls.busy
                ? const SizedBox(
                    width: 13,
                    height: 13,
                    child: CircularProgressIndicator(
                      strokeWidth: 1.6,
                      color: _yellow,
                    ),
                  )
                : Icon(controls.icon, size: 16, color: _yellow),
          ),
        ),
      ),
    );
  }
}

class _TurnSummaryFileRow extends StatelessWidget {
  const _TurnSummaryFileRow({
    required this.file,
    required this.workspacePath,
    required this.onShowArtifactInReview,
    required this.onOpenBrowserTarget,
    required this.onOpenArtifact,
  });

  final DiffFileSummary file;
  final String workspacePath;
  final ValueChanged<String> onShowArtifactInReview;
  final ValueChanged<String> onOpenBrowserTarget;
  final Future<void> Function(String path, ArtifactOpenAction action)
      onOpenArtifact;

  @override
  Widget build(BuildContext context) {
    return Row(
      children: [
        Expanded(
          child: _InlineArtifactFileLink(
            link: ArtifactFileLink.fromPath(
              file.path,
              workspacePath,
            ),
            onShowArtifactInReview: onShowArtifactInReview,
            onOpenBrowserTarget: onOpenBrowserTarget,
            onOpenArtifact: onOpenArtifact,
            color: _text,
          ),
        ),
        const SizedBox(width: 8),
        Text(
          '+${file.added}',
          style: const TextStyle(
            color: _green,
            fontSize: 12,
            fontWeight: _appFontWeight,
          ),
        ),
        const SizedBox(width: 6),
        Text(
          '-${file.removed}',
          style: const TextStyle(
            color: _red,
            fontSize: 12,
            fontWeight: _appFontWeight,
          ),
        ),
      ],
    );
  }
}

class _TurnActivitySummary extends StatefulWidget {
  const _TurnActivitySummary({
    required this.display,
    this.onStopRunningTool,
    this.turnChangeControls,
    required this.workspacePath,
    required this.runtimeBaseUrl,
    required this.onShowArtifactInReview,
    required this.onOpenBrowserTarget,
    required this.onOpenArtifact,
  });

  final TurnActivitySummaryDisplay display;
  final VoidCallback? onStopRunningTool;
  final TurnChangeSummaryControls? turnChangeControls;
  final String workspacePath;
  final String runtimeBaseUrl;
  final ValueChanged<String> onShowArtifactInReview;
  final ValueChanged<String> onOpenBrowserTarget;
  final Future<void> Function(String path, ArtifactOpenAction action)
      onOpenArtifact;

  @override
  State<_TurnActivitySummary> createState() => _TurnActivitySummaryState();
}

class _TurnActivitySummaryState extends State<_TurnActivitySummary> {
  bool _expanded = false;

  @override
  Widget build(BuildContext context) {
    final display = widget.display;
    if (!display.hasActivity) {
      return const SizedBox.shrink();
    }
    final running = display.status == TurnActivityStatus.running;
    final failed = display.status == TurnActivityStatus.failed;
    final success = display.status == TurnActivityStatus.success;
    final latestTool = display.tools.isEmpty ? null : display.tools.last.tool;
    final statusColor = failed
        ? _red
        : running
            ? _toolRunningText
            : success
                ? _green
                : _muted;
    final titleColor = failed
        ? _red
        : running
            ? _toolRunningText
            : success
                ? _toolDoneText
                : _muted;
    final hasExpandedDetails =
        display.tools.isNotEmpty || display.changedFiles.isNotEmpty;
    final changedFiles = display.changedFiles.take(8).toList();
    final extraFiles = display.changedFiles.length - changedFiles.length;
    final imageRefs = _toolImageAssetRefs(
      display.tools.map((toolDisplay) => toolDisplay.tool),
      workspacePath: widget.workspacePath,
    );
    final previewUrls = detectLocalPreviewUrls(
      display.tools.map((toolDisplay) {
        final tool = toolDisplay.tool;
        return '${tool.input}\n${terminalToolDisplayOutput(tool)}';
      }).join('\n'),
      sourceKey: latestTool?.key ?? '',
    );
    final controls = widget.turnChangeControls;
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
        padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 6),
        decoration: BoxDecoration(
          color: running
              ? const Color(0x129ca3af)
              : failed
                  ? const Color(0x0fff6b8a)
                  : Colors.transparent,
          borderRadius: BorderRadius.circular(8),
        ),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              children: [
                Icon(
                  _expanded
                      ? Icons.keyboard_arrow_down
                      : Icons.keyboard_arrow_right,
                  size: 16,
                  color: _muted,
                ),
                const SizedBox(width: 4),
                Icon(
                  latestTool == null
                      ? Icons.difference_outlined
                      : toolIcon(latestTool.name, latestTool.input),
                  size: 15,
                  color: titleColor,
                ),
                const SizedBox(width: 8),
                Expanded(
                  child: running
                      ? _RunningToolRevealText(
                          display.collapsedLabel,
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: TextStyle(
                            fontSize: _responsiveToolCallFontSize(context),
                            fontWeight: _appFontWeight,
                            letterSpacing: 0,
                          ),
                        )
                      : Text(
                          display.collapsedLabel,
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: TextStyle(
                            color: titleColor,
                            fontSize: _responsiveToolCallFontSize(context),
                            fontWeight: _appFontWeight,
                            letterSpacing: 0,
                          ),
                        ),
                ),
                if (running && widget.onStopRunningTool != null) ...[
                  const SizedBox(width: 6),
                  _ToolStopButton(onStop: widget.onStopRunningTool!),
                ] else if (controls != null) ...[
                  const SizedBox(width: 6),
                  _TurnChangeSummaryButton(controls: controls),
                ] else if (!running && latestTool == null) ...[
                  const SizedBox(width: 8),
                  Icon(
                    success ? Icons.check_rounded : Icons.circle,
                    size: success ? 15 : 7,
                    color: statusColor,
                  ),
                ],
              ],
            ),
            if ((controls?.error.trim().isNotEmpty ?? false)) ...[
              const SizedBox(height: 6),
              Text(
                controls!.error,
                maxLines: 2,
                overflow: TextOverflow.ellipsis,
                style: const TextStyle(
                  color: _red,
                  fontSize: 12,
                  height: 1.25,
                ),
              ),
            ],
            if (!_expanded && previewUrls.isNotEmpty) ...[
              const SizedBox(height: 8),
              _ToolBrowserPreviewActions(
                urls: previewUrls,
                onOpenBrowserTarget: widget.onOpenBrowserTarget,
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
                _ToolRow(
                  tool: toolDisplay.tool,
                  onStopRunningTool: widget.onStopRunningTool,
                  workspacePath: widget.workspacePath,
                  runtimeBaseUrl: widget.runtimeBaseUrl,
                  onShowArtifactInReview: widget.onShowArtifactInReview,
                  onOpenBrowserTarget: widget.onOpenBrowserTarget,
                  onOpenArtifact: widget.onOpenArtifact,
                ),
                const SizedBox(height: 4),
              ],
              if (changedFiles.isNotEmpty) ...[
                const SizedBox(height: 2),
                for (var index = 0; index < changedFiles.length; index++) ...[
                  _TurnSummaryFileRow(
                    file: changedFiles[index],
                    workspacePath: widget.workspacePath,
                    onShowArtifactInReview: widget.onShowArtifactInReview,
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
                      color: _muted,
                      fontSize: _responsiveToolCallFontSize(context),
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
      style: TextStyle(
        color: color,
        fontSize: 11,
        fontWeight: _appFontWeight,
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
  });

  final String text;
  final TextStyle style;
  final int? maxLines;
  final TextOverflow? overflow;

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
      fontWeight: widget.style.fontWeight ?? _appFontWeight,
      letterSpacing: widget.style.letterSpacing ?? 0,
    );
    return AnimatedBuilder(
      animation: _controller,
      builder: (context, child) {
        return ShaderMask(
          blendMode: BlendMode.srcIn,
          shaderCallback: (bounds) {
            final width = math.max(bounds.width, 1);
            final left = -width + (width * 2 * _controller.value);
            return const LinearGradient(
              begin: Alignment.centerLeft,
              end: Alignment.centerRight,
              colors: [
                Color(0xff999999),
                Colors.white,
                Color(0xff999999),
              ],
              stops: [0.2, 0.5, 0.8],
            ).createShader(Rect.fromLTWH(left, 0, width * 2, bounds.height));
          },
          child: child,
        );
      },
      child: Text(
        widget.text,
        maxLines: widget.maxLines,
        overflow: widget.overflow,
        style: effectiveStyle,
      ),
    );
  }
}

class _ToolRow extends StatefulWidget {
  const _ToolRow({
    required this.tool,
    this.onStopRunningTool,
    required this.workspacePath,
    required this.runtimeBaseUrl,
    required this.onShowArtifactInReview,
    required this.onOpenBrowserTarget,
    required this.onOpenArtifact,
  });

  final RuntimeTool tool;
  final VoidCallback? onStopRunningTool;
  final String workspacePath;
  final String runtimeBaseUrl;
  final ValueChanged<String> onShowArtifactInReview;
  final ValueChanged<String> onOpenBrowserTarget;
  final Future<void> Function(String path, ArtifactOpenAction action)
      onOpenArtifact;

  @override
  State<_ToolRow> createState() => _ToolRowState();
}

class _ToolRowState extends State<_ToolRow> {
  bool _expanded = false;

  @override
  Widget build(BuildContext context) {
    final tool = widget.tool;
    final imageRefs = _toolImageAssetRefs(
      [tool],
      workspacePath: widget.workspacePath,
    );
    final summary = buildToolLineSummary(tool);
    final statusText = toolLineStatusText(tool);
    final secondaryMeta = toolLineSecondaryMeta(tool, summary);
    final changeArtifactLink = summary.filePath.trim().isEmpty ||
            tool.running ||
            !isFileChangeTool(tool)
        ? null
        : ArtifactFileLink.fromPath(summary.filePath, widget.workspacePath);
    final failed = toolLineFailed(tool);
    final statusColor = failed
        ? _red
        : tool.running
            ? _toolRunningText
            : _green;
    final titleColor = failed
        ? _red
        : tool.running
            ? _toolRunningText
            : _toolDoneText;
    final success = toolLineSucceeded(tool);
    final hasDetails = tool.input.trim().isNotEmpty ||
        tool.output.trim().isNotEmpty ||
        imageRefs.isNotEmpty;
    final previewUrls = detectLocalPreviewUrls(
      '${tool.input}\\n${terminalToolDisplayOutput(tool)}',
      sourceKey: tool.key,
    );
    return InkWell(
      onTap: !hasDetails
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
        padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 6),
        decoration: BoxDecoration(
          color: tool.running
              ? const Color(0x149ca3af)
              : failed
                  ? const Color(0x10ff6b8a)
                  : Colors.transparent,
          borderRadius: BorderRadius.circular(8),
        ),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              children: [
                _ToolIcon(
                  tool: tool,
                  color: titleColor,
                ),
                const SizedBox(width: 8),
                Expanded(
                  child: tool.running
                      ? _RunningToolRevealText(
                          summary.title,
                          overflow: TextOverflow.ellipsis,
                          style: TextStyle(
                            fontSize: _responsiveToolCallFontSize(context),
                            fontWeight: _appFontWeight,
                            letterSpacing: 0,
                          ),
                        )
                      : changeArtifactLink != null
                          ? _InlineArtifactFileLink(
                              link: changeArtifactLink,
                              onShowArtifactInReview:
                                  widget.onShowArtifactInReview,
                              onOpenBrowserTarget: widget.onOpenBrowserTarget,
                              onOpenArtifact: widget.onOpenArtifact,
                              color: titleColor,
                              fontSize: _responsiveToolCallFontSize(context),
                            )
                          : Text(
                              summary.title,
                              overflow: TextOverflow.ellipsis,
                              style: TextStyle(
                                color: titleColor,
                                fontSize: _responsiveToolCallFontSize(context),
                                fontWeight: _appFontWeight,
                                letterSpacing: 0,
                              ),
                            ),
                ),
                if (secondaryMeta.isNotEmpty) ...[
                  const SizedBox(width: 8),
                  Flexible(
                    child: Text(
                      secondaryMeta,
                      overflow: TextOverflow.ellipsis,
                      style: TextStyle(
                        color: _muted,
                        fontSize: _responsiveToolCallFontSize(context),
                      ),
                    ),
                  ),
                ],
                if (summary.added > 0) ...[
                  const SizedBox(width: 6),
                  _ToolDeltaChip(
                    value: '+${summary.added}',
                    color: _green,
                  ),
                ],
                if (summary.removed > 0) ...[
                  const SizedBox(width: 4),
                  _ToolDeltaChip(
                    value: '-${summary.removed}',
                    color: _red,
                  ),
                ],
                if (hasDetails) ...[
                  const SizedBox(width: 4),
                  Icon(
                    _expanded
                        ? Icons.keyboard_arrow_up
                        : Icons.keyboard_arrow_down,
                    size: 16,
                    color: _muted,
                  ),
                ],
                if (statusText.isNotEmpty || success) ...[
                  const SizedBox(width: 8),
                  AnimatedSwitcher(
                    duration: const Duration(milliseconds: 160),
                    child: _ToolStatusIndicator(
                      key: ValueKey('$success:$statusText'),
                      text: statusText,
                      success: success,
                      color: statusColor,
                    ),
                  ),
                ],
                if (tool.running && widget.onStopRunningTool != null) ...[
                  const SizedBox(width: 6),
                  _ToolStopButton(onStop: widget.onStopRunningTool!),
                ],
              ],
            ),
            if (previewUrls.isNotEmpty) ...[
              const SizedBox(height: 6),
              _ToolBrowserPreviewActions(
                urls: previewUrls,
                onOpenBrowserTarget: widget.onOpenBrowserTarget,
              ),
            ],
            if (_expanded || imageRefs.isNotEmpty) ...[
              const SizedBox(height: 8),
              if (simplifyToolName(tool.name) == 'terminal')
                _RunToolShellDetail(tool: tool)
              else
                _CompactToolDetail(
                  tool: tool,
                  summary: summary,
                  workspacePath: widget.workspacePath,
                  runtimeBaseUrl: widget.runtimeBaseUrl,
                  onShowArtifactInReview: widget.onShowArtifactInReview,
                  onOpenBrowserTarget: widget.onOpenBrowserTarget,
                  onOpenArtifact: widget.onOpenArtifact,
                ),
            ],
          ],
        ),
      ),
    );
  }
}

class _ToolIcon extends StatelessWidget {
  const _ToolIcon({
    required this.tool,
    required this.color,
  });

  final RuntimeTool tool;
  final Color color;

  @override
  Widget build(BuildContext context) {
    final label = simplifyToolName(tool.name);
    return Tooltip(
      message: label,
      child: Icon(
        toolIcon(tool.name, tool.input),
        size: 16,
        color: color,
      ),
    );
  }
}

class _ToolStopButton extends StatelessWidget {
  const _ToolStopButton({required this.onStop});

  final VoidCallback onStop;

  @override
  Widget build(BuildContext context) {
    return Tooltip(
      message: 'Stop current turn',
      child: InkResponse(
        onTap: onStop,
        radius: 13,
        borderRadius: BorderRadius.circular(999),
        child: const SizedBox(
          width: 22,
          height: 22,
          child: Icon(
            Icons.stop_rounded,
            size: 14,
            color: _red,
          ),
        ),
      ),
    );
  }
}

class _ToolBrowserPreviewActions extends StatelessWidget {
  const _ToolBrowserPreviewActions({
    required this.urls,
    required this.onOpenBrowserTarget,
  });

  final List<DetectedPreviewUrl> urls;
  final ValueChanged<String> onOpenBrowserTarget;

  @override
  Widget build(BuildContext context) {
    if (urls.isEmpty) {
      return const SizedBox.shrink();
    }
    if (urls.length == 1) {
      final url = urls.single;
      return Align(
        alignment: Alignment.centerLeft,
        child: TextButton.icon(
          key: const ValueKey('tool-open-browser-preview'),
          onPressed: () => onOpenBrowserTarget(url.uri.toString()),
          icon: const Icon(Icons.web_asset_outlined, size: 14),
          label:
              Text('${browserPreviewActionLabel(urls)} · ${url.displayLabel}'),
        ),
      );
    }
    return Align(
      alignment: Alignment.centerLeft,
      child: PopupMenuButton<String>(
        key: const ValueKey('tool-open-browser-preview-menu'),
        tooltip: 'Open Browser preview',
        color: _surface,
        onSelected: onOpenBrowserTarget,
        itemBuilder: (context) => [
          for (final url in urls)
            PopupMenuItem(
              value: url.uri.toString(),
              child: Text(url.displayLabel),
            ),
        ],
        child: Padding(
          padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 6),
          child: Row(
            mainAxisSize: MainAxisSize.min,
            children: [
              const Icon(Icons.web_asset_outlined, size: 14, color: _blue),
              const SizedBox(width: 6),
              Text(
                browserPreviewActionLabel(urls),
                style: const TextStyle(color: _blue, fontSize: 12),
              ),
            ],
          ),
        ),
      ),
    );
  }
}

class _ToolStatusIndicator extends StatelessWidget {
  const _ToolStatusIndicator({
    super.key,
    required this.text,
    required this.success,
    required this.color,
  });

  final String text;
  final bool success;
  final Color color;

  @override
  Widget build(BuildContext context) {
    final label = success ? _successStatusMeta(text) : text;
    return Row(
      mainAxisSize: MainAxisSize.min,
      children: [
        if (success)
          const Tooltip(
            message: 'success',
            child: Icon(
              Icons.check_rounded,
              size: 15,
              color: _green,
            ),
          ),
        if (label.isNotEmpty) ...[
          if (success) const SizedBox(width: 4),
          !success && label == 'running'
              ? _RunningToolRevealText(
                  label,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(
                    fontSize: _responsiveToolCallFontSize(context),
                    fontWeight: _appFontWeight,
                    letterSpacing: 0,
                  ),
                )
              : Text(
                  label,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(
                    color: success ? _muted : color,
                    fontSize: _responsiveToolCallFontSize(context),
                    fontWeight: _appFontWeight,
                    letterSpacing: 0,
                  ),
                ),
        ],
      ],
    );
  }
}

class _ToolDeltaChip extends StatelessWidget {
  const _ToolDeltaChip({required this.value, required this.color});

  final String value;
  final Color color;

  @override
  Widget build(BuildContext context) {
    return Text(
      value,
      style: TextStyle(
        color: color,
        fontSize: _responsiveToolCallFontSize(context),
        fontWeight: _appFontWeight,
      ),
    );
  }
}

class _RunToolShellDetail extends StatelessWidget {
  const _RunToolShellDetail({required this.tool});

  final RuntimeTool tool;

  @override
  Widget build(BuildContext context) {
    final command = _toolCommand(tool.input).trim();
    final output = terminalToolDisplayOutput(tool).trimRight();
    final exitText = toolLineStatusText(tool);
    final failed = toolLineFailed(tool);
    final title = command.isNotEmpty ? command : toolTitle(tool);
    return Container(
      width: double.infinity,
      decoration: BoxDecoration(
        color: _terminalBackground,
        borderRadius: BorderRadius.circular(10),
      ),
      clipBehavior: Clip.antiAlias,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Container(
            width: double.infinity,
            padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 7),
            color: _terminalPaneBackground.withValues(alpha: 0.7),
            child: Row(
              children: [
                const _ShellWindowDot(color: Color(0xffff6b8a)),
                const SizedBox(width: 5),
                const _ShellWindowDot(color: Color(0xfff0d35a)),
                const SizedBox(width: 5),
                const _ShellWindowDot(color: Color(0xff83d982)),
                const SizedBox(width: 9),
                Expanded(
                  child: Text(
                    title,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: TextStyle(
                      color: _terminalText.withValues(alpha: 0.82),
                      fontSize: _responsiveToolCallFontSize(context),
                      fontFamily: 'monospace',
                    ),
                  ),
                ),
                if (exitText.isNotEmpty) ...[
                  const SizedBox(width: 8),
                  Text(
                    exitText,
                    style: TextStyle(
                      color: failed ? _red : _green,
                      fontSize: _responsiveToolCallFontSize(context) - 1,
                      fontFamily: 'monospace',
                    ),
                  ),
                ],
              ],
            ),
          ),
          ConstrainedBox(
            constraints: const BoxConstraints(maxHeight: 280),
            child: SingleChildScrollView(
              padding: const EdgeInsets.fromLTRB(12, 10, 12, 12),
              child: SingleChildScrollView(
                scrollDirection: Axis.horizontal,
                child: _RunToolShellTranscript(
                  command: command,
                  output: output,
                  running: tool.running,
                ),
              ),
            ),
          ),
        ],
      ),
    );
  }
}

class _ShellWindowDot extends StatelessWidget {
  const _ShellWindowDot({required this.color});

  final Color color;

  @override
  Widget build(BuildContext context) {
    return Container(
      width: 8,
      height: 8,
      decoration: BoxDecoration(color: color, shape: BoxShape.circle),
    );
  }
}

class _RunToolShellTranscript extends StatelessWidget {
  const _RunToolShellTranscript({
    required this.command,
    required this.output,
    required this.running,
  });

  final String command;
  final String output;
  final bool running;

  @override
  Widget build(BuildContext context) {
    final text = _runToolShellText(
      command: command,
      output: output,
      running: running,
    );
    final baseStyle = TextStyle(
      color: _terminalText,
      fontSize: _responsiveToolCallDetailFontSize(context),
      height: 1.32,
      fontFamily: 'monospace',
      fontWeight: _appFontWeight,
    );
    return SelectableText.rich(
      TextSpan(
        style: baseStyle,
        children: _shellTranscriptSpans(text),
      ),
    );
  }
}

List<TextSpan> _shellTranscriptSpans(String text) {
  final spans = <TextSpan>[];
  final normalized = text.replaceAll('\r\n', '\n').replaceAll('\r', '\n');
  final lines = normalized.split('\n');
  for (var index = 0; index < lines.length; index += 1) {
    final line = lines[index];
    final cleanLine = stripAnsiCodes(line);
    if (cleanLine.startsWith(r'$ ')) {
      spans.add(const TextSpan(
        text: r'$ ',
        style: TextStyle(color: _terminalAccent),
      ));
      spans.addAll(ansiTextSpans(
        line.substring(math.min(2, line.length)),
        fallbackColor: _terminalText,
      ));
    } else if (cleanLine == 'No output yet…' || cleanLine == 'No output') {
      spans.add(TextSpan(
        text: cleanLine,
        style: TextStyle(color: _muted.withValues(alpha: 0.78)),
      ));
    } else {
      spans.addAll(ansiTextSpans(line, fallbackColor: _terminalText));
    }
    if (index != lines.length - 1) {
      spans.add(const TextSpan(text: '\n'));
    }
  }
  return spans;
}

String _runToolShellText({
  required String command,
  required String output,
  bool running = false,
}) {
  final buffer = StringBuffer();
  if (command.trim().isNotEmpty) {
    buffer.writeln('\$ ${command.trim()}');
  }
  if (output.trim().isNotEmpty) {
    if (buffer.isNotEmpty) {
      buffer.writeln();
    }
    buffer.write(output.trimRight());
  }
  if (buffer.isEmpty) {
    return running ? 'No output yet…' : 'No output';
  }
  return buffer.toString();
}

class _CompactToolDetail extends StatelessWidget {
  const _CompactToolDetail({
    required this.tool,
    required this.summary,
    required this.workspacePath,
    required this.runtimeBaseUrl,
    required this.onShowArtifactInReview,
    required this.onOpenBrowserTarget,
    required this.onOpenArtifact,
  });

  final RuntimeTool tool;
  final ToolLineSummary summary;
  final String workspacePath;
  final String runtimeBaseUrl;
  final ValueChanged<String> onShowArtifactInReview;
  final ValueChanged<String> onOpenBrowserTarget;
  final Future<void> Function(String path, ArtifactOpenAction action)
      onOpenArtifact;

  @override
  Widget build(BuildContext context) {
    final imageRefs = _toolImageAssetRefs(
      [tool],
      workspacePath: workspacePath,
    );
    final rawDiff = extractToolRawDiff(tool, workspacePath: workspacePath);
    final diffFiles = parseReviewDiffFiles(rawDiff).take(3).toList();
    final hasDiffPreview = diffFiles.isNotEmpty;
    final details = buildToolFriendlyDetails(tool)
        .where((detail) =>
            !hasDiffPreview ||
            !const {'content', 'old string', 'new string', 'patch'}
                .contains(detail.label.trim().toLowerCase()))
        .map((detail) => ToolFriendlyDetail(
              label: detail.label,
              value: previewText(detail.value, max: 260),
              isError: detail.isError,
            ))
        .where((detail) => detail.value.trim().isNotEmpty)
        .where((detail) =>
            imageRefs.isEmpty || detail.label.trim().toLowerCase() != 'result')
        .take(6)
        .toList();
    final patchLines = extractToolPatchPreviewLines(tool).take(8).toList();
    final showArtifactLink = summary.filePath.isNotEmpty;
    return Container(
      width: double.infinity,
      padding: const EdgeInsets.fromLTRB(8, 6, 8, 4),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          if (imageRefs.isNotEmpty) ...[
            _ToolImageAssetsPreview(
              imageRefs: imageRefs,
              runtimeBaseUrl: runtimeBaseUrl,
              onOpenArtifact: onOpenArtifact,
            ),
            const SizedBox(height: 8),
          ],
          if (hasDiffPreview) ...[
            _ToolCodeChangesPreview(diffFiles: diffFiles),
            const SizedBox(height: 8),
          ],
          if (!hasDiffPreview && patchLines.isNotEmpty) ...[
            for (final line in patchLines) _PatchPreviewLine(line: line),
            const SizedBox(height: 8),
          ],
          for (final detail in details)
            _ShortDetailLine(
              label: detail.label,
              value: detail.value,
              color: detail.isError ? _red : _muted,
            ),
          if (showArtifactLink)
            Align(
              alignment: Alignment.centerRight,
              child: _InlineArtifactFileLink(
                link: ArtifactFileLink.fromPath(
                  summary.filePath,
                  workspacePath,
                ),
                onShowArtifactInReview: onShowArtifactInReview,
                onOpenBrowserTarget: onOpenBrowserTarget,
                onOpenArtifact: onOpenArtifact,
                fontSize: _responsiveToolCallFontSize(context),
              ),
            ),
        ],
      ),
    );
  }
}

class _ToolCodeChangesPreview extends StatelessWidget {
  const _ToolCodeChangesPreview({required this.diffFiles});

  final List<ReviewDiffFile> diffFiles;

  @override
  Widget build(BuildContext context) {
    final displayedFiles = diffFiles.take(3).toList();
    final totalAdded = diffFiles.fold<int>(0, (sum, file) => sum + file.added);
    final totalRemoved =
        diffFiles.fold<int>(0, (sum, file) => sum + file.removed);
    return Container(
      width: double.infinity,
      padding: const EdgeInsets.all(8),
      decoration: BoxDecoration(
        color: const Color(0x10191923),
        borderRadius: BorderRadius.circular(9),
        border: Border.all(color: const Color(0x303b4352)),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Row(
            children: [
              const Icon(Icons.difference_outlined, size: 14, color: _yellow),
              const SizedBox(width: 6),
              const Expanded(
                child: Text(
                  'Code changes',
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(
                    color: _text,
                    fontSize: 12,
                    fontWeight: _appStrongFontWeight,
                  ),
                ),
              ),
              Text(
                '${diffFiles.length} ${diffFiles.length == 1 ? 'file' : 'files'}',
                style: const TextStyle(color: _muted, fontSize: 11),
              ),
              const SizedBox(width: 8),
              Text(
                '+$totalAdded',
                style: const TextStyle(
                  color: _green,
                  fontSize: 11,
                  fontWeight: _appStrongFontWeight,
                ),
              ),
              const SizedBox(width: 4),
              Text(
                '-$totalRemoved',
                style: const TextStyle(
                  color: _red,
                  fontSize: 11,
                  fontWeight: _appStrongFontWeight,
                ),
              ),
            ],
          ),
          const SizedBox(height: 8),
          for (var index = 0; index < displayedFiles.length; index++) ...[
            _ToolDiffFilePreview(file: displayedFiles[index]),
            if (index != displayedFiles.length - 1) const SizedBox(height: 8),
          ],
          if (diffFiles.length > displayedFiles.length) ...[
            const SizedBox(height: 7),
            Text(
              '+${diffFiles.length - displayedFiles.length} more changed ${diffFiles.length - displayedFiles.length == 1 ? 'file' : 'files'}',
              style: const TextStyle(color: _muted, fontSize: 11),
            ),
          ],
        ],
      ),
    );
  }
}

class _ToolDiffFilePreview extends StatelessWidget {
  const _ToolDiffFilePreview({required this.file});

  final ReviewDiffFile file;

  @override
  Widget build(BuildContext context) {
    final lines = file.lines.take(18).toList();
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Row(
          children: [
            Expanded(
              child: Text(
                file.path,
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
                style: const TextStyle(
                  color: _text,
                  fontSize: 12,
                  fontWeight: _appFontWeight,
                ),
              ),
            ),
            const SizedBox(width: 8),
            Text(
              '+${file.added}',
              style: const TextStyle(
                color: _green,
                fontSize: 11,
                fontWeight: _appStrongFontWeight,
              ),
            ),
            const SizedBox(width: 4),
            Text(
              '-${file.removed}',
              style: const TextStyle(
                color: _red,
                fontSize: 11,
                fontWeight: _appStrongFontWeight,
              ),
            ),
          ],
        ),
        const SizedBox(height: 6),
        _DiffCodeBlock(lines: lines),
        if (file.lines.length > lines.length) ...[
          const SizedBox(height: 5),
          Text(
            '${file.lines.length - lines.length} more diff ${file.lines.length - lines.length == 1 ? 'line' : 'lines'}',
            style: const TextStyle(color: _muted, fontSize: 11),
          ),
        ],
      ],
    );
  }
}

class _ToolImageAssetRef {
  const _ToolImageAssetRef({
    required this.path,
    required this.url,
  });

  final String path;
  final String url;
}

List<_ToolImageAssetRef> _toolImageAssetRefs(
  Iterable<RuntimeTool> tools, {
  String workspacePath = '',
}) {
  final refs = <_ToolImageAssetRef>[];
  final seen = <String>{};

  void addRef(String rawPath, String rawUrl) {
    final path = rawPath.trim();
    final url = rawUrl.trim();
    if (isHttpUrl(path)) {
      final key = path;
      if (seen.add(key)) {
        refs.add(_ToolImageAssetRef(path: '', url: path));
      }
      return;
    }
    final pathUri = Uri.tryParse(path);
    if (pathUri != null && pathUri.scheme.toLowerCase() == 'file') {
      final filePath = pathUri.toFilePath();
      final key = filePath;
      if (key.isNotEmpty && seen.add(key)) {
        refs.add(_ToolImageAssetRef(path: filePath, url: url));
      }
      return;
    }
    final resolvedPath =
        path.isEmpty ? '' : artifactAbsolutePath(path, workspacePath);
    final key = resolvedPath.isNotEmpty ? resolvedPath : url;
    if (key.isEmpty || !seen.add(key)) {
      return;
    }
    refs.add(_ToolImageAssetRef(path: resolvedPath, url: url));
  }

  for (final tool in tools) {
    final count = math.max(tool.imagePaths.length, tool.imageUrls.length);
    for (var index = 0; index < count; index++) {
      final path =
          index < tool.imagePaths.length ? tool.imagePaths[index].trim() : '';
      final url =
          index < tool.imageUrls.length ? tool.imageUrls[index].trim() : '';
      addRef(path, url);
    }
    for (final path in [
      ...extractToolPaths(tool.output),
      ...extractToolPaths(tool.input),
    ]) {
      if (isImageAttachmentPath(path)) {
        addRef(path, '');
      }
    }
  }
  return refs;
}

class _ToolImageAssetsPreview extends StatelessWidget {
  const _ToolImageAssetsPreview({
    required this.imageRefs,
    required this.runtimeBaseUrl,
    required this.onOpenArtifact,
    this.compact = false,
  });

  final List<_ToolImageAssetRef> imageRefs;
  final String runtimeBaseUrl;
  final Future<void> Function(String path, ArtifactOpenAction action)
      onOpenArtifact;
  final bool compact;

  @override
  Widget build(BuildContext context) {
    final refs = imageRefs
        .where((ref) => ref.path.trim().isNotEmpty || ref.url.trim().isNotEmpty)
        .toList(growable: false);
    if (refs.isEmpty) {
      return const SizedBox.shrink();
    }
    if (compact) {
      return SingleChildScrollView(
        scrollDirection: Axis.horizontal,
        child: Row(
          children: [
            for (var index = 0; index < refs.length; index++) ...[
              _ToolImageAssetCard(
                imageRef: refs[index],
                runtimeBaseUrl: runtimeBaseUrl,
                compact: true,
                onOpenArtifact: onOpenArtifact,
              ),
              if (index != refs.length - 1) const SizedBox(width: 8),
            ],
          ],
        ),
      );
    }
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        for (var index = 0; index < refs.length; index++) ...[
          _ToolImageAssetCard(
            imageRef: refs[index],
            runtimeBaseUrl: runtimeBaseUrl,
            onOpenArtifact: onOpenArtifact,
          ),
          if (index != refs.length - 1) const SizedBox(height: 8),
        ],
      ],
    );
  }
}

class _ToolImageAssetCard extends StatelessWidget {
  const _ToolImageAssetCard({
    required this.imageRef,
    required this.runtimeBaseUrl,
    required this.onOpenArtifact,
    this.labelOverride,
    this.compact = false,
  });

  final _ToolImageAssetRef imageRef;
  final String runtimeBaseUrl;
  final Future<void> Function(String path, ArtifactOpenAction action)
      onOpenArtifact;
  final String? labelOverride;
  final bool compact;

  @override
  Widget build(BuildContext context) {
    final path = imageRef.path.trim();
    final file = !kIsWeb && path.isNotEmpty ? io.File(path) : null;
    final exists = file?.existsSync() ?? false;
    final imageUrl = _resolvedRuntimeImageUrl(imageRef.url, runtimeBaseUrl);
    final label = _firstNonEmpty([
      labelOverride ?? '',
      _toolImageAssetLabel(imageRef),
    ]);
    final previewHeight = compact ? 96.0 : 220.0;
    final fallback = _ToolImageAssetFallback(
      label: label,
      height: compact ? 96.0 : 120.0,
    );
    Widget preview;
    if (exists && file != null) {
      preview = Image.file(
        file,
        width: double.infinity,
        height: previewHeight,
        fit: compact ? BoxFit.cover : BoxFit.contain,
        errorBuilder: (context, error, stackTrace) => fallback,
      );
    } else if (imageUrl.isNotEmpty) {
      preview = Image.network(
        imageUrl,
        width: double.infinity,
        height: previewHeight,
        fit: compact ? BoxFit.cover : BoxFit.contain,
        errorBuilder: (context, error, stackTrace) => fallback,
      );
    } else {
      preview = fallback;
    }
    return Container(
      width: compact ? 176 : double.infinity,
      constraints: compact ? null : const BoxConstraints(maxWidth: 420),
      decoration: BoxDecoration(
        color: const Color(0x14000000),
        border: Border.all(color: _line.withValues(alpha: 0.7)),
        borderRadius: BorderRadius.circular(compact ? 8 : 12),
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
            child: preview,
          ),
          Container(
            width: double.infinity,
            padding: EdgeInsets.symmetric(
              horizontal: compact ? 8 : 10,
              vertical: compact ? 6 : 8,
            ),
            decoration: const BoxDecoration(
              border: Border(top: BorderSide(color: _line)),
            ),
            child: Row(
              children: [
                const Icon(Icons.image_outlined, size: 15, color: _yellow),
                const SizedBox(width: 6),
                Expanded(
                  child: SelectableText(
                    label,
                    maxLines: 1,
                    style: TextStyle(
                      color: _muted,
                      fontSize: _responsiveToolCallDetailFontSize(context),
                      fontWeight: _appFontWeight,
                    ),
                  ),
                ),
                if (!compact && exists) ...[
                  const SizedBox(width: 6),
                  TextButton.icon(
                    onPressed: () => onOpenArtifact(
                      path,
                      ArtifactOpenAction.finder,
                    ),
                    icon: const Icon(Icons.folder_open_outlined, size: 14),
                    label: Text(
                      'Reveal',
                      style: TextStyle(
                        fontSize: _responsiveToolCallDetailFontSize(context),
                      ),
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

class _ToolImageAssetFallback extends StatelessWidget {
  const _ToolImageAssetFallback({
    required this.label,
    required this.height,
  });

  final String label;
  final double height;

  @override
  Widget build(BuildContext context) {
    return Container(
      width: double.infinity,
      height: height,
      alignment: Alignment.center,
      color: _terminalBackground,
      padding: const EdgeInsets.all(12),
      child: Text(
        'Image asset: $label',
        textAlign: TextAlign.center,
        maxLines: 3,
        overflow: TextOverflow.ellipsis,
        style: TextStyle(
          color: _muted,
          fontSize: _responsiveToolCallDetailFontSize(context),
          fontWeight: _appFontWeight,
        ),
      ),
    );
  }
}

String _toolImageAssetLabel(_ToolImageAssetRef ref) {
  final path = ref.path.trim();
  if (path.isNotEmpty) {
    final name = path.split(RegExp(r'[\\/]')).last;
    return name.isEmpty ? path : name;
  }
  final urlName = _imageUrlBasename(ref.url);
  return urlName.isEmpty ? ref.url.trim() : urlName;
}

String _imageUrlBasename(String rawUrl) {
  final value = rawUrl.trim();
  if (value.isEmpty) {
    return '';
  }
  final uri = Uri.tryParse(value);
  if (uri == null) {
    return '';
  }
  final segments = uri.pathSegments;
  return segments.isEmpty ? '' : segments.last;
}

String _resolvedRuntimeImageUrl(String rawUrl, String runtimeBaseUrl) {
  final value = rawUrl.trim();
  if (value.isEmpty) {
    return '';
  }
  final uri = Uri.tryParse(value);
  if (uri != null && uri.hasScheme) {
    return uri.toString();
  }
  final base = Uri.tryParse(runtimeBaseUrl.trim().isEmpty
      ? _defaultApiBaseUrl
      : runtimeBaseUrl.trim());
  if (base == null || !base.hasScheme) {
    return '';
  }
  return base.resolve(value).toString();
}

class _PatchPreviewLine extends StatelessWidget {
  const _PatchPreviewLine({required this.line});

  final String line;

  @override
  Widget build(BuildContext context) {
    final added = line.startsWith('+');
    final removed = line.startsWith('-');
    final color = added
        ? _green
        : removed
            ? _red
            : _muted;
    final background = added
        ? const Color(0x1c83d982)
        : removed
            ? const Color(0x22ff6b8a)
            : Colors.transparent;
    return Container(
      width: double.infinity,
      margin: const EdgeInsets.only(bottom: 2),
      padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 3),
      decoration: added || removed
          ? BoxDecoration(
              color: background,
              borderRadius: BorderRadius.circular(5),
            )
          : null,
      child: Text(
        line,
        maxLines: 1,
        overflow: TextOverflow.ellipsis,
        style: TextStyle(
          color: color,
          fontSize: _responsiveToolCallDetailFontSize(context),
          height: 1.25,
          fontFamily: 'monospace',
          fontWeight: added || removed ? _appFontWeight : _appFontWeight,
        ),
      ),
    );
  }
}

class _ShortDetailLine extends StatelessWidget {
  const _ShortDetailLine({
    required this.label,
    required this.value,
    this.color = _muted,
  });

  final String label;
  final String value;
  final Color color;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.only(bottom: 6),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          SizedBox(
            width: 64,
            child: Text(
              label,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: TextStyle(
                color: _muted,
                fontSize: _responsiveToolCallFontSize(context),
                fontWeight: _appFontWeight,
              ),
            ),
          ),
          const SizedBox(width: 6),
          Expanded(
            child: SelectableText(
              value,
              maxLines: 3,
              style: TextStyle(
                color: color,
                fontSize: _responsiveToolCallDetailFontSize(context),
                height: 1.35,
                fontFamily: 'monospace',
              ),
            ),
          ),
        ],
      ),
    );
  }
}

class _AskPromptView extends StatefulWidget {
  const _AskPromptView({
    required this.ask,
    required this.onAnswer,
    required this.showQuickAnswers,
    required this.assistantText,
  });

  final RuntimeAsk ask;
  final Future<void> Function(RuntimeAsk ask, String answer) onAnswer;
  final bool showQuickAnswers;
  final String assistantText;

  @override
  State<_AskPromptView> createState() => _AskPromptViewState();
}

class _AskPromptViewState extends State<_AskPromptView> {
  final _controller = TextEditingController();
  final _focusNode = FocusNode(debugLabel: 'ask prompt options');
  final _selected = <String>{};
  int _highlightedOption = 0;
  bool _submitting = false;

  @override
  void initState() {
    super.initState();
    _focusNode.addListener(_handleFocusChange);
    _requestOptionFocus();
  }

  @override
  void didUpdateWidget(covariant _AskPromptView oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (oldWidget.ask.id != widget.ask.id ||
        oldWidget.ask.question != widget.ask.question) {
      _selected.clear();
      _highlightedOption = 0;
    }
    if (_highlightedOption >= widget.ask.options.length) {
      _highlightedOption = math.max(0, widget.ask.options.length - 1);
    }
    _requestOptionFocus();
  }

  @override
  void dispose() {
    _focusNode.removeListener(_handleFocusChange);
    _focusNode.dispose();
    _controller.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final ask = widget.ask;
    final answered = ask.answered;
    final quickAnswers = widget.showQuickAnswers
        ? askQuickAnswerSuggestions(ask, assistantText: widget.assistantText)
        : const <String>[];
    return KeyboardListener(
      focusNode: _focusNode,
      onKeyEvent: _handleKeyEvent,
      child: Container(
        margin: const EdgeInsets.only(bottom: 6),
        padding: const EdgeInsets.fromLTRB(12, 10, 12, 10),
        decoration: BoxDecoration(
          color: answered ? const Color(0x08191923) : const Color(0x0d7dd3fc),
          border: const Border(left: BorderSide(color: _blue, width: 2)),
        ),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Icon(
                  answered
                      ? Icons.check_circle_outline
                      : Icons.help_outline_rounded,
                  size: 17,
                  color: answered ? _green : _blue,
                ),
                const SizedBox(width: 9),
                Expanded(
                  child: Text(
                    answered ? 'Answered: ${ask.answer}' : ask.question,
                    style: const TextStyle(
                      color: _text,
                      fontWeight: _appFontWeight,
                      height: 1.35,
                    ),
                  ),
                ),
              ],
            ),
            if (ask.error != null) ...[
              const SizedBox(height: 6),
              Text(ask.error!, style: const TextStyle(color: _red)),
            ],
            if (!answered) ...[
              if (quickAnswers.isNotEmpty) ...[
                const SizedBox(height: 10),
                _QuickAskAnswerRow(
                  answers: quickAnswers,
                  disabled: _submitting,
                  onAnswer: _submit,
                ),
              ],
              if (ask.options.isNotEmpty) ...[
                const SizedBox(height: 8),
                Wrap(
                  spacing: 8,
                  runSpacing: 8,
                  children: [
                    for (final option in ask.options)
                      _AskOptionButton(
                        label: option,
                        index: ask.options.indexOf(option) + 1,
                        selected: _selected.contains(option),
                        highlighted: _focusNode.hasFocus &&
                            _highlightedOption == ask.options.indexOf(option),
                        disabled: _submitting,
                        onTap: () {
                          _chooseOption(ask.options.indexOf(option));
                        },
                      ),
                    if (ask.multiple && _selected.isNotEmpty)
                      FilledButton.icon(
                        onPressed: _submitting
                            ? null
                            : () => _submit(_selected.join(', ')),
                        icon: _submitting
                            ? const SizedBox(
                                width: 14,
                                height: 14,
                                child:
                                    CircularProgressIndicator(strokeWidth: 2),
                              )
                            : const Icon(Icons.check),
                        label: const Text('Submit selected'),
                      ),
                  ],
                ),
              ],
              const SizedBox(height: 10),
              Row(
                children: [
                  Expanded(
                    child: TextField(
                      controller: _controller,
                      minLines: 1,
                      maxLines: 3,
                      decoration: const InputDecoration(
                        hintText: 'Type an answer',
                        isDense: true,
                        border: OutlineInputBorder(),
                      ),
                      enabled: !_submitting,
                      onSubmitted: _submit,
                    ),
                  ),
                  const SizedBox(width: 8),
                  IconButton.filled(
                    tooltip: 'Submit answer',
                    onPressed:
                        _submitting ? null : () => _submit(_controller.text),
                    icon: _submitting
                        ? const SizedBox(
                            width: 16,
                            height: 16,
                            child: CircularProgressIndicator(strokeWidth: 2),
                          )
                        : const Icon(Icons.send),
                  ),
                ],
              ),
            ],
          ],
        ),
      ),
    );
  }

  void _requestOptionFocus() {
    if (widget.ask.answered || widget.ask.options.isEmpty) {
      return;
    }
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (!mounted || widget.ask.answered || widget.ask.options.isEmpty) {
        return;
      }
      if (!_focusNode.hasFocus) {
        _focusNode.requestFocus();
      }
    });
  }

  void _handleFocusChange() {
    if (mounted) {
      setState(() {});
    }
  }

  void _handleKeyEvent(KeyEvent event) {
    if (event is! KeyDownEvent ||
        widget.ask.answered ||
        _submitting ||
        widget.ask.options.isEmpty) {
      return;
    }
    final optionIndex = _optionIndexForKey(event.logicalKey);
    if (optionIndex != null) {
      _chooseOption(optionIndex);
      return;
    }
    if (event.logicalKey == LogicalKeyboardKey.arrowRight ||
        event.logicalKey == LogicalKeyboardKey.arrowDown) {
      setState(() {
        _highlightedOption =
            (_highlightedOption + 1) % widget.ask.options.length;
      });
      return;
    }
    if (event.logicalKey == LogicalKeyboardKey.arrowLeft ||
        event.logicalKey == LogicalKeyboardKey.arrowUp) {
      setState(() {
        _highlightedOption =
            (_highlightedOption - 1 + widget.ask.options.length) %
                widget.ask.options.length;
      });
      return;
    }
    if (event.logicalKey == LogicalKeyboardKey.enter ||
        event.logicalKey == LogicalKeyboardKey.numpadEnter) {
      if (widget.ask.multiple && _selected.isNotEmpty) {
        _submit(_selected.join(', '));
        return;
      }
      _chooseOption(_highlightedOption);
      return;
    }
    if (event.logicalKey == LogicalKeyboardKey.space) {
      _chooseOption(_highlightedOption);
    }
  }

  int? _optionIndexForKey(LogicalKeyboardKey key) {
    const digitKeys = [
      LogicalKeyboardKey.digit1,
      LogicalKeyboardKey.digit2,
      LogicalKeyboardKey.digit3,
      LogicalKeyboardKey.digit4,
      LogicalKeyboardKey.digit5,
      LogicalKeyboardKey.digit6,
      LogicalKeyboardKey.digit7,
      LogicalKeyboardKey.digit8,
      LogicalKeyboardKey.digit9,
    ];
    const numpadKeys = [
      LogicalKeyboardKey.numpad1,
      LogicalKeyboardKey.numpad2,
      LogicalKeyboardKey.numpad3,
      LogicalKeyboardKey.numpad4,
      LogicalKeyboardKey.numpad5,
      LogicalKeyboardKey.numpad6,
      LogicalKeyboardKey.numpad7,
      LogicalKeyboardKey.numpad8,
      LogicalKeyboardKey.numpad9,
    ];
    var index = digitKeys.indexOf(key);
    if (index < 0) {
      index = numpadKeys.indexOf(key);
    }
    if (index < 0 || index >= widget.ask.options.length) {
      return null;
    }
    return index;
  }

  void _chooseOption(int index) {
    if (index < 0 ||
        index >= widget.ask.options.length ||
        widget.ask.answered ||
        _submitting) {
      return;
    }
    final option = widget.ask.options[index];
    setState(() {
      _highlightedOption = index;
    });
    if (widget.ask.multiple) {
      setState(() {
        if (_selected.contains(option)) {
          _selected.remove(option);
        } else {
          _selected.add(option);
        }
      });
      return;
    }
    _submit(option);
  }

  Future<void> _submit(String answer) async {
    final trimmed = answer.trim();
    if (trimmed.isEmpty || widget.ask.answered || _submitting) {
      return;
    }
    setState(() {
      _submitting = true;
    });
    await widget.onAnswer(widget.ask, trimmed);
    if (!mounted) {
      return;
    }
    setState(() {
      _submitting = false;
    });
  }
}

class _QuickAskAnswerRow extends StatelessWidget {
  const _QuickAskAnswerRow({
    required this.answers,
    required this.disabled,
    required this.onAnswer,
  });

  final List<String> answers;
  final bool disabled;
  final ValueChanged<String> onAnswer;

  @override
  Widget build(BuildContext context) {
    return Wrap(
      spacing: 6,
      runSpacing: 6,
      children: [
        for (final answer in answers)
          InkWell(
            borderRadius: BorderRadius.circular(999),
            onTap: disabled ? null : () => onAnswer(answer),
            child: Container(
              padding: const EdgeInsets.symmetric(horizontal: 9, vertical: 5),
              decoration: BoxDecoration(
                color: const Color(0x10191923),
                borderRadius: BorderRadius.circular(999),
                border: Border.all(color: const Color(0x303b4352)),
              ),
              child: Text(
                answer,
                style: const TextStyle(
                  color: _text,
                  fontSize: 12,
                  fontWeight: _appFontWeight,
                  height: 1.1,
                ),
              ),
            ),
          ),
      ],
    );
  }
}

class _AskOptionButton extends StatelessWidget {
  const _AskOptionButton({
    required this.label,
    required this.index,
    required this.selected,
    required this.highlighted,
    required this.disabled,
    required this.onTap,
  });

  final String label;
  final int index;
  final bool selected;
  final bool highlighted;
  final bool disabled;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    return Tooltip(
      message: disabled ? 'Submitting answer' : 'Answer with this option',
      child: InkWell(
        borderRadius: BorderRadius.circular(10),
        onTap: disabled ? null : onTap,
        child: AnimatedContainer(
          duration: const Duration(milliseconds: 160),
          constraints: const BoxConstraints(maxWidth: 360),
          padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 8),
          decoration: BoxDecoration(
            color: selected
                ? const Color(0x2427d17f)
                : highlighted
                    ? const Color(0x187dd3fc)
                    : const Color(0x14191923),
            borderRadius: BorderRadius.circular(10),
            border: Border.all(
              color: selected
                  ? const Color(0x8827d17f)
                  : highlighted
                      ? const Color(0x887dd3fc)
                      : const Color(0x333b4352),
            ),
          ),
          child: Row(
            mainAxisSize: MainAxisSize.min,
            children: [
              Container(
                width: 20,
                height: 20,
                alignment: Alignment.center,
                decoration: BoxDecoration(
                  color: selected
                      ? const Color(0x3327d17f)
                      : const Color(0x18111117),
                  borderRadius: BorderRadius.circular(999),
                ),
                child: Text(
                  '$index',
                  style: TextStyle(
                    color: selected
                        ? _green
                        : highlighted
                            ? _blue
                            : _muted,
                    fontSize: 11,
                    fontWeight: _appStrongFontWeight,
                  ),
                ),
              ),
              const SizedBox(width: 8),
              Flexible(
                child: Text(
                  label,
                  maxLines: 3,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(
                    color: disabled ? _muted : _text,
                    fontSize: 12,
                    height: 1.25,
                  ),
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }
}
