// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Extracted from conversation.dart to keep conversation UI maintainable.
part of '../../tastecode_ui.dart';

class _Header extends StatelessWidget {
  const _Header({
    required this.title,
    required this.projectName,
    required this.status,
    required this.AutoByTaste,
    required this.serverOnline,
    required this.serverStatusDetail,
    required this.darkPanelsMode,
    required this.leftSidebarVisible,
    required this.rightPanelVisible,
    required this.terminalVisible,
    required this.developerLogsAvailable,
    required this.developerLogsVisible,
    required this.titleBarInset,
    required this.mobileLayout,
    required this.onToggleLeftSidebar,
    required this.onToggleReviewPanel,
    required this.onNewChat,
    required this.onRefreshWorkspace,
    required this.onPrepareCommit,
    required this.onRunGitAction,
    required this.onToggleTerminal,
    required this.onToggleDeveloperLogs,
    required this.onTogglePaletteMode,
    required this.onOpenServerControl,
    required this.onPairRuntime,
    this.showSidebarToggle = true,
    this.showBrand = true,
  });

  final String title;
  final String projectName;
  final String status;
  final RuntimeAutoByTasteStatus? AutoByTaste;
  final bool serverOnline;
  final String serverStatusDetail;
  final bool darkPanelsMode;
  final bool leftSidebarVisible;
  final bool rightPanelVisible;
  final bool terminalVisible;
  final bool developerLogsAvailable;
  final bool developerLogsVisible;
  final double titleBarInset;
  final bool mobileLayout;
  final VoidCallback onToggleLeftSidebar;
  final VoidCallback onToggleReviewPanel;
  final VoidCallback onNewChat;
  final Future<void> Function() onRefreshWorkspace;
  final VoidCallback onPrepareCommit;
  final ValueChanged<RuntimeGitAction> onRunGitAction;
  final VoidCallback onToggleTerminal;
  final VoidCallback onToggleDeveloperLogs;
  final VoidCallback onTogglePaletteMode;
  final VoidCallback onOpenServerControl;
  final VoidCallback onPairRuntime;
  final bool showSidebarToggle;
  final bool showBrand;

  @override
  Widget build(BuildContext context) {
    final width = MediaQuery.sizeOf(context).width;
    final compact = mobileLayout || width < tcTabletBreakpoint;
    final narrow = mobileLayout || width < tcMobileBreakpoint;
    final horizontalPadding = mobileLayout ? 10.0 : 10.0;
    final titleBarControlHeight = mobileLayout ? 30.0 : 24.0;
    final titleBarPillPadding = mobileLayout
        ? const EdgeInsets.symmetric(horizontal: 13, vertical: 6)
        : const EdgeInsets.symmetric(horizontal: 10, vertical: 4);
    const titleBarPillRadius = 6.0;
    final titleBarLabelSize = mobileLayout ? 12.0 : 11.0;
    final palette = context.tcPalette;
    final accent = darkPanelsMode ? palette.yellow : palette.text;
    final brandBackground = palette.headerBrandBackground;
    return DragToMoveArea(
      child: Container(
        height: mobileLayout ? 54 : 38,
        padding: EdgeInsets.only(
          left: horizontalPadding + titleBarInset,
          right: horizontalPadding,
        ),
        decoration: BoxDecoration(
          color: palette.surface,
          border: Border(bottom: BorderSide(color: palette.line)),
        ),
        child: Row(
          children: [
            if (showSidebarToggle) ...[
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
              const SizedBox(width: 8),
            ],
            if (!narrow) ...[
              if (showBrand) ...[
                _HeaderBrandButton(
                  controlHeight: titleBarControlHeight,
                  padding: titleBarPillPadding,
                  radius: titleBarPillRadius,
                  fontSize: titleBarLabelSize,
                  background: brandBackground,
                  onPressed: onRefreshWorkspace,
                ),
                const SizedBox(width: 14),
              ],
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
                      style: TextStyle(
                        color: palette.text,
                        fontSize: 14,
                        fontWeight: tcAppFontWeight,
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
                          style: TextStyle(
                            color: accent,
                            fontSize: 13,
                            fontWeight: palette.strongFontWeight,
                          ),
                        ),
                      ),
                    ),
                    const SizedBox(width: 8),
                    Icon(Icons.more_horiz, size: 18, color: palette.muted),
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
            _ServerControlButton(
              online: serverOnline,
              detail: serverStatusDetail,
              onPressed: onOpenServerControl,
            ),
            if (!mobileLayout) ...[
              const SizedBox(width: 4),
              _HeaderIconButton(
                tooltip: 'Pair mobile device with this desktop runtime',
                icon: Icons.phone_iphone,
                selected: serverOnline,
                onPressed: onPairRuntime,
              ),
            ],
            const SizedBox(width: 4),
            _HeaderIconButton(
              tooltip: darkPanelsMode
                  ? 'Light mode override — auto dark mode starts at 6 PM'
                  : 'Dark mode override — auto light mode starts at 6 AM',
              icon: darkPanelsMode
                  ? Icons.light_mode_outlined
                  : Icons.dark_mode_outlined,
              selected: darkPanelsMode,
              onPressed: onTogglePaletteMode,
            ),
            const _TerminalSplitDivider(axis: Axis.vertical),
            _HeaderIconButton(
              tooltip: terminalVisible ? 'Hide terminal' : 'Show terminal',
              icon: terminalVisible ? Icons.keyboard_hide : Icons.terminal,
              onPressed: onToggleTerminal,
            ),
            if (developerLogsAvailable) ...[
              const _TerminalSplitDivider(axis: Axis.vertical),
              _HeaderIconButton(
                tooltip: developerLogsVisible
                    ? 'Hide developer logs'
                    : 'Developer logs',
                icon: Icons.bug_report_outlined,
                selected: developerLogsVisible,
                onPressed: onToggleDeveloperLogs,
              ),
            ],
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

class _HeaderBrandButton extends StatelessWidget {
  const _HeaderBrandButton({
    required this.controlHeight,
    required this.padding,
    required this.radius,
    required this.fontSize,
    required this.background,
    required this.onPressed,
  });

  final double controlHeight;
  final EdgeInsetsGeometry padding;
  final double radius;
  final double fontSize;
  final Color background;
  final Future<void> Function() onPressed;

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;
    return InkWell(
      borderRadius: BorderRadius.circular(radius),
      onTap: onPressed,
      child: Container(
        constraints: BoxConstraints(minHeight: controlHeight),
        padding: padding,
        decoration: BoxDecoration(
          color: background,
          borderRadius: BorderRadius.circular(radius),
        ),
        child: Row(
          mainAxisSize: MainAxisSize.min,
          children: [
            Flexible(
              child: Text(
                'AutoByTaste',
                overflow: TextOverflow.ellipsis,
                maxLines: 1,
                style: TextStyle(
                  color: palette.darkPanels
                      ? palette.appBackground
                      : const Color(0xff171c28),
                  fontWeight: tcAppStrongFontWeight,
                  fontSize: fontSize,
                ),
              ),
            ),
            const SizedBox(width: 6),
            Text(
              'v$tasteCodeAppVersion',
              style: TextStyle(
                color: (palette.darkPanels
                        ? palette.appBackground
                        : const Color(0xff171c28))
                    .withValues(alpha: 0.72),
                fontWeight: FontWeight.w600,
                fontSize: fontSize - 1,
              ),
            ),
          ],
        ),
      ),
    );
  }
}

class _AutoByTasteGateBadge extends StatelessWidget {
  const _AutoByTasteGateBadge({required this.status});

  final RuntimeAutoByTasteStatus status;

  @override
  Widget build(BuildContext context) {
    final mobile = isMobileLayout(context);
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
          color: context.tcPalette.selectedFill,
          borderRadius: BorderRadius.circular(999),
          border: Border.all(color: context.tcPalette.selectedBorder),
        ),
        child: Row(
          mainAxisSize: MainAxisSize.min,
          children: [
            Icon(
              status.blocked ? Icons.lock_outline : Icons.bolt_outlined,
              size: iconSize,
              color: context.tcPalette.text,
            ),
            SizedBox(width: mobile ? 6 : 5),
            Text(
              status.label,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: TextStyle(
                color: context.tcPalette.text,
                fontSize: fontSize,
                fontWeight: tcAppStrongFontWeight,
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
    final mobile = isMobileLayout(context);
    final size = mobile ? 30.0 : 24.0;
    final iconSize = mobile ? 18.0 : 15.0;
    final radius = mobile ? 10.0 : 8.0;
    final palette = context.tcPalette;
    final accent = palette.darkPanels ? palette.yellow : palette.text;
    return Tooltip(
      message: tooltip,
      child: Listener(
        behavior: HitTestBehavior.opaque,
        onPointerUp: (_) => onPressed(),
        child: Container(
          width: size,
          height: size,
          decoration: BoxDecoration(
            color:
                selected ? accent.withValues(alpha: 0.13) : Colors.transparent,
            borderRadius: BorderRadius.circular(radius),
          ),
          child: Icon(
            icon,
            size: iconSize,
            color: selected ? accent : palette.muted,
          ),
        ),
      ),
    );
  }
}

class _ServerControlButton extends StatelessWidget {
  const _ServerControlButton({
    required this.online,
    required this.detail,
    required this.onPressed,
  });

  final bool online;
  final String detail;
  final VoidCallback onPressed;

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;
    final statusColor = online ? palette.green : palette.red;
    final label = online ? 'Server online' : 'Server offline';
    final message = detail.trim().isEmpty
        ? 'Server control\n$label'
        : 'Server control\n$label\n$detail';
    final mobile = isMobileLayout(context);
    final size = mobile ? 30.0 : 24.0;
    final iconSize = mobile ? 18.0 : 15.0;
    final dotSize = mobile ? 8.0 : 6.0;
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
            color: statusColor.withValues(alpha: 0.12),
            borderRadius: BorderRadius.circular(radius),
          ),
          child: Stack(
            alignment: Alignment.center,
            clipBehavior: Clip.none,
            children: [
              Icon(
                Icons.dns_outlined,
                size: iconSize,
                color: palette.muted,
              ),
              Positioned(
                right: mobile ? 5 : 4,
                bottom: mobile ? 5 : 4,
                child: Container(
                  width: dotSize,
                  height: dotSize,
                  decoration: BoxDecoration(
                    color: statusColor,
                    shape: BoxShape.circle,
                    border: Border.all(color: palette.surface, width: 1),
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

class _CommitButton extends StatelessWidget {
  const _CommitButton({
    required this.onPrepareCommit,
    required this.onRunGitAction,
  });

  final VoidCallback onPrepareCommit;
  final ValueChanged<RuntimeGitAction> onRunGitAction;

  @override
  Widget build(BuildContext context) {
    final mobile = isMobileLayout(context);
    final height = mobile ? 30.0 : 24.0;
    final horizontalPadding = mobile ? 12.0 : 9.0;
    final iconSize = mobile ? 16.0 : 13.0;
    final chevronSize = mobile ? 15.0 : 12.0;
    final palette = context.tcPalette;
    return PopupMenuButton<_CommitMenuAction>(
      tooltip: 'Git actions',
      color: palette.surface,
      elevation: 8,
      shape: RoundedRectangleBorder(
        borderRadius: BorderRadius.circular(12),
        side: BorderSide(color: palette.line),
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
          color: palette.surface,
          borderRadius: BorderRadius.circular(10),
          border: Border.all(color: palette.line),
        ),
        child: Row(
          mainAxisSize: MainAxisSize.min,
          children: [
            Icon(Icons.tune, size: iconSize, color: palette.text),
            SizedBox(width: mobile ? 7 : 5),
            Text(
              'Commit',
              style:
                  TextStyle(color: palette.text, fontWeight: tcAppFontWeight),
            ),
            SizedBox(width: mobile ? 4 : 3),
            Icon(Icons.expand_more, size: chevronSize, color: palette.muted),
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
          Icon(icon, size: 18, color: context.tcPalette.text),
          const SizedBox(width: 10),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              mainAxisSize: MainAxisSize.min,
              children: [
                Text(
                  title,
                  style: TextStyle(color: context.tcPalette.text, fontSize: 13),
                ),
                const SizedBox(height: 2),
                Text(
                  subtitle,
                  style:
                      TextStyle(color: context.tcPalette.muted, fontSize: 11),
                ),
              ],
            ),
          ),
        ],
      ),
    );
  }
}
