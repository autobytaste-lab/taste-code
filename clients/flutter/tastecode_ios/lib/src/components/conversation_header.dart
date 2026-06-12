// Extracted from conversation.dart to keep conversation UI maintainable.
part of '../../main.dart';

class _Header extends StatelessWidget {
  const _Header({
    required this.title,
    required this.projectName,
    required this.diff,
    required this.status,
    required this.AutoByTaste,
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
  final RuntimeAutoByTastetatus? AutoByTaste;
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
            if (!narrow && (AutoByTaste?.active ?? false)) ...[
              _AutoByTasteGateBadge(status: AutoByTaste!),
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

class _AutoByTasteGateBadge extends StatelessWidget {
  const _AutoByTasteGateBadge({required this.status});

  final RuntimeAutoByTastetatus status;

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
