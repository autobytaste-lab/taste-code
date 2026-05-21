// Shared right-sidebar tab primitives. This keeps tab chrome and fallback
// selection reusable as workflow/plugin tabs grow.
part of '../tastecode_ui.dart';

enum RightSidebarTabGroup {
  defaultTabs,
  workflow,
  plugin,
  artifact,
  browser,
  other,
}

String rightSidebarTabGroupLabel(RightSidebarTabGroup group) {
  switch (group) {
    case RightSidebarTabGroup.defaultTabs:
      return 'Default';
    case RightSidebarTabGroup.workflow:
      return 'Workflow';
    case RightSidebarTabGroup.plugin:
      return 'Plugins';
    case RightSidebarTabGroup.artifact:
      return 'Artifacts';
    case RightSidebarTabGroup.browser:
      return 'Browser';
    case RightSidebarTabGroup.other:
      return 'Other';
  }
}

class RightSidebarTabDescriptor<T> {
  const RightSidebarTabDescriptor({
    required this.id,
    required this.mode,
    required this.label,
    required this.icon,
    this.available = true,
    this.open = true,
    this.selected = false,
    this.closable = true,
    this.restorable = false,
    this.restoreLabel,
    this.group = RightSidebarTabGroup.other,
    this.subtitle,
    this.useCase,
    this.guide,
    this.pinned = false,
    this.onTap,
    this.onClose,
    this.onRestore,
  });

  final String id;
  final T mode;
  final String label;
  final IconData icon;
  final bool available;
  final bool open;
  final bool selected;
  final bool closable;
  final bool restorable;
  final String? restoreLabel;
  final RightSidebarTabGroup group;
  final String? subtitle;
  final String? useCase;
  final String? guide;
  final bool pinned;
  final VoidCallback? onTap;
  final VoidCallback? onClose;
  final VoidCallback? onRestore;

  bool get visible => available && open;

  bool get canRestore => available && restorable && !open;
}

T effectiveRightSidebarMode<T>({
  required T mode,
  required List<RightSidebarTabDescriptor<T>> tabs,
  required T fallback,
}) {
  for (final tab in tabs) {
    if (tab.mode == mode && tab.visible) {
      return mode;
    }
  }
  for (final tab in tabs) {
    if (tab.visible) {
      return tab.mode;
    }
  }
  return fallback;
}

List<RightSidebarTabDescriptor<T>> visibleRightSidebarTabs<T>(
  List<RightSidebarTabDescriptor<T>> tabs,
) {
  return tabs.where((tab) => tab.visible).toList();
}

List<RightSidebarTabDescriptor<T>> restorableRightSidebarTabs<T>(
  List<RightSidebarTabDescriptor<T>> tabs,
) {
  return tabs.where((tab) => tab.canRestore).toList();
}

Map<RightSidebarTabGroup, List<RightSidebarTabDescriptor<T>>>
    rightSidebarTabsByGroup<T>(List<RightSidebarTabDescriptor<T>> tabs) {
  final grouped = <RightSidebarTabGroup, List<RightSidebarTabDescriptor<T>>>{};
  for (final tab in tabs) {
    grouped
        .putIfAbsent(tab.group, () => <RightSidebarTabDescriptor<T>>[])
        .add(tab);
  }
  return grouped;
}

bool rightSidebarCanBulkClose<T>(RightSidebarTabDescriptor<T> tab) {
  return tab.visible && !tab.pinned && tab.closable && tab.onClose != null;
}

bool hasOpenRightSidebarTabs<T>(List<RightSidebarTabDescriptor<T>> tabs) {
  return tabs.any((tab) => tab.visible);
}

class _RightSidebarTabStrip<T> extends StatelessWidget {
  const _RightSidebarTabStrip({
    required this.tabs,
    required this.expanded,
    required this.onRestore,
    required this.onRefresh,
    this.onToggleExpanded,
    this.onCollapse,
  });

  final List<RightSidebarTabDescriptor<T>> tabs;
  final bool expanded;
  final ValueChanged<T> onRestore;
  final Future<void> Function() onRefresh;
  final VoidCallback? onToggleExpanded;
  final VoidCallback? onCollapse;

  @override
  Widget build(BuildContext context) {
    final visibleTabs = tabs.where((tab) => tab.visible).toList();
    return SizedBox(
      height: 30,
      child: Row(
        children: [
          Expanded(
            child: SingleChildScrollView(
              scrollDirection: Axis.horizontal,
              child: Row(
                children: [
                  for (var i = 0; i < visibleTabs.length; i += 1) ...[
                    if (i > 0) const SizedBox(width: 3),
                    _RightSidebarTabButton(
                      tab: visibleTabs[i],
                    ),
                  ],
                ],
              ),
            ),
          ),
          const SizedBox(width: 4),
          _RightSidebarTabManagerButton<T>(
            tabs: tabs,
            onRestore: onRestore,
            onCollapse: onCollapse,
          ),
          _RightSidebarRestoreTabsButton<T>(
            tabs: tabs,
            onRestore: onRestore,
          ),
          _RightPanelIconButton(
            tooltip: 'Refresh diff',
            onPressed: onRefresh,
            icon: Icons.refresh,
          ),
          if (onToggleExpanded != null)
            _RightPanelIconButton(
              tooltip:
                  expanded ? 'Exit full right panel' : 'Expand right panel',
              onPressed: onToggleExpanded,
              icon: expanded
                  ? Icons.close_fullscreen_rounded
                  : Icons.open_in_full_rounded,
            ),
          if (onCollapse != null)
            _RightPanelIconButton(
              tooltip: 'Collapse right panel',
              onPressed: onCollapse,
              icon: Icons.keyboard_tab_rounded,
            ),
        ],
      ),
    );
  }
}

class _RightPanelIconButton extends StatelessWidget {
  const _RightPanelIconButton({
    required this.tooltip,
    required this.onPressed,
    required this.icon,
  });

  final String tooltip;
  final VoidCallback? onPressed;
  final IconData icon;

  @override
  Widget build(BuildContext context) {
    return IconButton(
      tooltip: tooltip,
      onPressed: onPressed,
      visualDensity: VisualDensity.compact,
      padding: EdgeInsets.zero,
      constraints: const BoxConstraints.tightFor(
        width: tcRightPanelControlSize,
        height: tcRightPanelControlSize,
      ),
      icon: Icon(icon,
          size: tcRightPanelIconSize, color: context.tcPalette.muted),
    );
  }
}

class _RightSidebarTabButton<T> extends StatelessWidget {
  const _RightSidebarTabButton({required this.tab});

  final RightSidebarTabDescriptor<T> tab;

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;
    final foreground = tab.selected
        ? palette.rightPanelTabSelectedForeground
        : palette.rightPanelTabForeground;
    final selectedBackground = palette.rightPanelTabSelectedFill;
    final showLabel = tab.selected;
    final useCase = (tab.useCase ?? '').trim();
    final tooltip = useCase.isEmpty ? tab.label : '${tab.label}: $useCase';
    return Tooltip(
      message: tooltip,
      waitDuration: const Duration(milliseconds: 450),
      child: Material(
        color: tab.selected ? selectedBackground : Colors.transparent,
        borderRadius: BorderRadius.circular(8),
        child: InkWell(
          key: ValueKey('right-panel-tab-${tab.id}'),
          borderRadius: BorderRadius.circular(8),
          onTap: tab.onTap,
          child: ConstrainedBox(
            constraints: BoxConstraints(
              minWidth: showLabel ? 0 : 26,
              minHeight: 26,
            ),
            child: Padding(
              padding: EdgeInsets.symmetric(
                horizontal: showLabel ? 7 : 5,
                vertical: 5,
              ),
              child: Row(
                mainAxisSize: MainAxisSize.min,
                children: [
                  Icon(tab.icon, size: 13, color: foreground),
                  if (showLabel) ...[
                    const SizedBox(width: 4),
                    Flexible(
                      child: Text(
                        tab.label,
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: TextStyle(
                          color: foreground,
                          fontWeight: tcAppFontWeight,
                          fontSize: tcRightPanelSmallFontSize,
                        ),
                      ),
                    ),
                    if (tab.closable && tab.onClose != null) ...[
                      const SizedBox(width: 2),
                      InkResponse(
                        key: ValueKey('review-tab-close-${tab.label}'),
                        radius: 9,
                        onTap: tab.onClose,
                        child: Icon(
                          Icons.close,
                          size: 11,
                          color: palette.muted,
                        ),
                      ),
                    ],
                  ],
                ],
              ),
            ),
          ),
        ),
      ),
    );
  }
}

Future<void> showRightSidebarTabGuide<T>(
  BuildContext context,
  RightSidebarTabDescriptor<T> tab,
) {
  final guide = (tab.guide ?? '').trim();
  final useCase = (tab.useCase ?? '').trim();
  return showDialog<void>(
    context: context,
    builder: (context) => AlertDialog(
      backgroundColor: context.tcPalette.surface,
      title: Row(
        children: [
          Icon(tab.icon, color: context.tcPalette.text, size: 20),
          const SizedBox(width: 8),
          Expanded(
            child: Text(
              tab.label,
              style: TextStyle(
                color: context.tcPalette.text,
                fontWeight: tcAppFontWeight,
              ),
            ),
          ),
        ],
      ),
      content: SizedBox(
        width: 380,
        child: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            if (useCase.isNotEmpty) ...[
              Text(
                'Use case',
                style: TextStyle(
                  color: context.tcPalette.muted,
                  fontSize: 12,
                  fontWeight: tcAppFontWeight,
                ),
              ),
              const SizedBox(height: 6),
              Text(
                useCase,
                style: TextStyle(
                    color: context.tcPalette.text, fontSize: 13, height: 1.35),
              ),
              const SizedBox(height: 14),
            ],
            Text(
              'Guide',
              style: TextStyle(
                color: context.tcPalette.muted,
                fontSize: 12,
                fontWeight: tcAppFontWeight,
              ),
            ),
            const SizedBox(height: 6),
            Text(
              guide.isEmpty ? 'No guide is available for this tab yet.' : guide,
              style: TextStyle(
                  color: context.tcPalette.text, fontSize: 13, height: 1.35),
            ),
          ],
        ),
      ),
      actions: [
        TextButton(
          onPressed: () => Navigator.of(context).pop(),
          child: const Text('Done'),
        ),
      ],
    ),
  );
}

class _RightSidebarUseCaseHeader<T> extends StatelessWidget {
  const _RightSidebarUseCaseHeader({required this.tab});

  final RightSidebarTabDescriptor<T> tab;

  @override
  Widget build(BuildContext context) {
    final useCase = (tab.useCase ?? '').trim();
    if (useCase.isEmpty) {
      return const SizedBox.shrink();
    }
    return SizedBox(
      height: 22,
      child: Row(
        children: [
          Icon(tab.icon, size: 12, color: context.tcPalette.text),
          const SizedBox(width: 5),
          Expanded(
            child: Text(
              useCase,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: TextStyle(
                color: context.tcPalette.muted,
                fontSize: 10.5,
                height: 1.15,
              ),
            ),
          ),
          if ((tab.guide ?? '').trim().isNotEmpty)
            _RightPanelIconButton(
              tooltip: 'About ${tab.label}',
              onPressed: () => showRightSidebarTabGuide(context, tab),
              icon: Icons.info_outline_rounded,
            ),
        ],
      ),
    );
  }
}

class _RightSidebarTabManagerButton<T> extends StatelessWidget {
  const _RightSidebarTabManagerButton({
    required this.tabs,
    required this.onRestore,
    this.onCollapse,
  });

  final List<RightSidebarTabDescriptor<T>> tabs;
  final ValueChanged<T> onRestore;
  final VoidCallback? onCollapse;

  @override
  Widget build(BuildContext context) {
    return _RightPanelIconButton(
      tooltip: 'Manage right panel tabs',
      onPressed: () => _showTabManager(context),
      icon: Icons.tab_outlined,
    );
  }

  Future<void> _showTabManager(BuildContext context) async {
    var query = '';
    await showDialog<void>(
      context: context,
      builder: (dialogContext) {
        return StatefulBuilder(
          builder: (context, setDialogState) {
            final normalizedQuery = query.trim().toLowerCase();
            bool matches(RightSidebarTabDescriptor<T> tab) {
              if (normalizedQuery.isEmpty) {
                return true;
              }
              final haystack = [
                tab.id,
                tab.label,
                tab.subtitle ?? '',
                tab.useCase ?? '',
                tab.guide ?? '',
                rightSidebarTabGroupLabel(tab.group),
              ].join(' ').toLowerCase();
              return haystack.contains(normalizedQuery);
            }

            final openTabs = visibleRightSidebarTabs(tabs)
                .where(matches)
                .toList(growable: false);
            final closedTabs = restorableRightSidebarTabs(tabs)
                .where(matches)
                .toList(growable: false);
            final previewTabs = visibleRightSidebarTabs(tabs)
                .where((tab) =>
                    (tab.group == RightSidebarTabGroup.browser ||
                        tab.group == RightSidebarTabGroup.artifact) &&
                    rightSidebarCanBulkClose(tab))
                .toList(growable: false);
            final pluginTabs = visibleRightSidebarTabs(tabs)
                .where((tab) =>
                    tab.group == RightSidebarTabGroup.plugin &&
                    rightSidebarCanBulkClose(tab))
                .toList(growable: false);
            final otherTabs = visibleRightSidebarTabs(tabs)
                .where((tab) => rightSidebarCanBulkClose(tab) && !tab.selected)
                .toList(growable: false);

            void closeTabs(List<RightSidebarTabDescriptor<T>> closeTabs) {
              Navigator.of(dialogContext).pop();
              for (final tab in closeTabs) {
                tab.onClose?.call();
              }
            }

            return AlertDialog(
              backgroundColor: context.tcPalette.surface,
              titlePadding: const EdgeInsets.fromLTRB(20, 18, 12, 0),
              contentPadding: const EdgeInsets.fromLTRB(20, 14, 20, 8),
              actionsPadding: const EdgeInsets.fromLTRB(12, 0, 12, 12),
              title: Row(
                children: [
                  Icon(Icons.tab_outlined,
                      color: context.tcPalette.text, size: 20),
                  const SizedBox(width: 8),
                  Expanded(
                    child: Text(
                      'Right panel tabs',
                      style: TextStyle(
                        color: context.tcPalette.text,
                        fontWeight: tcAppFontWeight,
                      ),
                    ),
                  ),
                  Text(
                    '${visibleRightSidebarTabs(tabs).length} open',
                    style:
                        TextStyle(color: context.tcPalette.muted, fontSize: 12),
                  ),
                ],
              ),
              content: SizedBox(
                width: 440,
                child: Column(
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    TextField(
                      key: const ValueKey('right-panel-tab-manager-search'),
                      autofocus: true,
                      style: TextStyle(color: context.tcPalette.text),
                      decoration: InputDecoration(
                        hintText: 'Search tabs',
                        hintStyle: TextStyle(color: context.tcPalette.muted),
                        prefixIcon: Icon(
                          Icons.search,
                          color: context.tcPalette.muted,
                          size: 18,
                        ),
                        isDense: true,
                        filled: true,
                        fillColor: context.tcPalette.sidebarBackground,
                        border: OutlineInputBorder(
                          borderRadius:
                              const BorderRadius.all(Radius.circular(12)),
                          borderSide: BorderSide(color: context.tcPalette.line),
                        ),
                        enabledBorder: OutlineInputBorder(
                          borderRadius:
                              const BorderRadius.all(Radius.circular(12)),
                          borderSide: BorderSide(color: context.tcPalette.line),
                        ),
                      ),
                      onChanged: (value) {
                        setDialogState(() {
                          query = value;
                        });
                      },
                    ),
                    const SizedBox(height: 12),
                    Flexible(
                      child: SingleChildScrollView(
                        child: Column(
                          mainAxisSize: MainAxisSize.min,
                          crossAxisAlignment: CrossAxisAlignment.stretch,
                          children: [
                            if (openTabs.isNotEmpty) ...[
                              _RightSidebarTabManagerSection<T>(
                                title: 'Open tabs',
                                tabs: openTabs,
                                onRestore: onRestore,
                                closeOnAction: () =>
                                    Navigator.of(dialogContext).pop(),
                              ),
                            ],
                            if (closedTabs.isNotEmpty) ...[
                              if (openTabs.isNotEmpty)
                                const SizedBox(height: 12),
                              _RightSidebarTabManagerSection<T>(
                                title: 'Closed / available',
                                tabs: closedTabs,
                                onRestore: onRestore,
                                closeOnAction: () =>
                                    Navigator.of(dialogContext).pop(),
                              ),
                            ],
                            if (openTabs.isEmpty && closedTabs.isEmpty)
                              Padding(
                                padding:
                                    const EdgeInsets.symmetric(vertical: 28),
                                child: Text(
                                  'No tabs match your search.',
                                  textAlign: TextAlign.center,
                                  style:
                                      TextStyle(color: context.tcPalette.muted),
                                ),
                              ),
                          ],
                        ),
                      ),
                    ),
                    const SizedBox(height: 12),
                    Wrap(
                      spacing: 8,
                      runSpacing: 8,
                      children: [
                        if (previewTabs.isNotEmpty)
                          OutlinedButton.icon(
                            onPressed: () => closeTabs(previewTabs),
                            icon: const Icon(Icons.close, size: 16),
                            label: const Text('Close previews'),
                          ),
                        if (pluginTabs.isNotEmpty)
                          OutlinedButton.icon(
                            onPressed: () => closeTabs(pluginTabs),
                            icon: const Icon(Icons.extension_off_outlined,
                                size: 16),
                            label: const Text('Close plugins'),
                          ),
                        if (otherTabs.isNotEmpty)
                          OutlinedButton.icon(
                            onPressed: () => closeTabs(otherTabs),
                            icon: const Icon(Icons.tab_unselected, size: 16),
                            label: const Text('Close other tabs'),
                          ),
                      ],
                    ),
                  ],
                ),
              ),
              actions: [
                if (onCollapse != null)
                  TextButton.icon(
                    onPressed: () {
                      Navigator.of(dialogContext).pop();
                      onCollapse?.call();
                    },
                    icon: const Icon(Icons.keyboard_tab_rounded, size: 16),
                    label: const Text('Collapse panel'),
                  ),
                TextButton(
                  onPressed: () => Navigator.of(dialogContext).pop(),
                  child: const Text('Done'),
                ),
              ],
            );
          },
        );
      },
    );
  }
}

class _RightSidebarTabManagerSection<T> extends StatelessWidget {
  const _RightSidebarTabManagerSection({
    required this.title,
    required this.tabs,
    required this.onRestore,
    required this.closeOnAction,
  });

  final String title;
  final List<RightSidebarTabDescriptor<T>> tabs;
  final ValueChanged<T> onRestore;
  final VoidCallback closeOnAction;

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;
    final grouped = rightSidebarTabsByGroup(tabs);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Text(
          title,
          style: TextStyle(
            color: context.tcPalette.muted,
            fontSize: 12,
            fontWeight: tcAppFontWeight,
          ),
        ),
        const SizedBox(height: 6),
        for (final entry in grouped.entries) ...[
          Padding(
            padding: const EdgeInsets.only(top: 6, bottom: 4),
            child: Text(
              rightSidebarTabGroupLabel(entry.key),
              style: TextStyle(color: palette.muted, fontSize: 11),
            ),
          ),
          for (final tab in entry.value)
            _RightSidebarTabManagerRow<T>(
              tab: tab,
              onRestore: onRestore,
              closeOnAction: closeOnAction,
            ),
        ],
      ],
    );
  }
}

class _RightSidebarTabManagerRow<T> extends StatelessWidget {
  const _RightSidebarTabManagerRow({
    required this.tab,
    required this.onRestore,
    required this.closeOnAction,
  });

  final RightSidebarTabDescriptor<T> tab;
  final ValueChanged<T> onRestore;
  final VoidCallback closeOnAction;

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;
    final accent = palette.darkPanels ? tcBlue : palette.text;
    final iconColor = tab.selected ? accent : palette.muted;
    final rowColor =
        tab.selected ? palette.selectedFill : palette.sidebarBackground;
    return Padding(
      padding: const EdgeInsets.only(bottom: 6),
      child: Material(
        color: rowColor,
        borderRadius: BorderRadius.circular(12),
        child: InkWell(
          key: ValueKey('right-panel-tab-row-${tab.id}'),
          borderRadius: BorderRadius.circular(12),
          onTap: () {
            closeOnAction();
            if (tab.visible) {
              tab.onTap?.call();
            } else if (tab.canRestore) {
              tab.onRestore?.call();
              onRestore(tab.mode);
            }
          },
          child: Padding(
            padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 9),
            child: Row(
              children: [
                Icon(tab.icon, size: 17, color: iconColor),
                const SizedBox(width: 10),
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    mainAxisSize: MainAxisSize.min,
                    children: [
                      Text(
                        tab.label,
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: TextStyle(
                          color: tab.available ? palette.text : palette.muted,
                          fontWeight: tcAppFontWeight,
                          fontSize: 13,
                        ),
                      ),
                      if ((tab.subtitle ?? '').trim().isNotEmpty)
                        Text(
                          tab.subtitle!,
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: TextStyle(
                              color: context.tcPalette.muted, fontSize: 11),
                        ),
                      if ((tab.useCase ?? '').trim().isNotEmpty)
                        Text(
                          tab.useCase!,
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: TextStyle(
                              color: context.tcPalette.muted, fontSize: 11),
                        ),
                    ],
                  ),
                ),
                if (tab.selected)
                  Padding(
                    padding: const EdgeInsets.only(right: 6),
                    child: Icon(Icons.check_circle, color: accent, size: 16),
                  ),
                if (tab.visible && tab.closable && tab.onClose != null)
                  IconButton(
                    key: ValueKey('right-panel-tab-close-${tab.id}'),
                    tooltip: 'Close ${tab.label}',
                    visualDensity: VisualDensity.compact,
                    onPressed: () {
                      closeOnAction();
                      tab.onClose?.call();
                    },
                    icon: Icon(Icons.close,
                        size: 16, color: context.tcPalette.muted),
                  )
                else if (tab.canRestore)
                  IconButton(
                    key: ValueKey('right-panel-tab-restore-${tab.id}'),
                    tooltip: 'Open ${tab.label}',
                    visualDensity: VisualDensity.compact,
                    onPressed: () {
                      closeOnAction();
                      tab.onRestore?.call();
                      onRestore(tab.mode);
                    },
                    icon: Icon(Icons.add,
                        size: 17, color: context.tcPalette.muted),
                  ),
              ],
            ),
          ),
        ),
      ),
    );
  }
}

class _RightSidebarRestoreTabsButton<T> extends StatelessWidget {
  const _RightSidebarRestoreTabsButton({
    required this.tabs,
    required this.onRestore,
  });

  final List<RightSidebarTabDescriptor<T>> tabs;
  final ValueChanged<T> onRestore;

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;
    final closedTabs = tabs.where((tab) => tab.canRestore).toList();
    final hasClosedTabs = closedTabs.isNotEmpty;
    return PopupMenuButton<T>(
      tooltip: hasClosedTabs ? 'Open closed tabs' : 'All default tabs open',
      enabled: hasClosedTabs,
      color: context.tcPalette.surface,
      itemBuilder: (context) => [
        for (final tab in closedTabs)
          PopupMenuItem(
            value: tab.mode,
            onTap: () {
              tab.onRestore?.call();
              onRestore(tab.mode);
            },
            child: ArtifactMenuRow(
              icon: tab.icon,
              label: tab.restoreLabel ?? 'Open ${tab.label}',
            ),
          ),
      ],
      child: SizedBox(
        width: 30,
        height: 30,
        child: Icon(
          Icons.add,
          size: 17,
          color: hasClosedTabs
              ? palette.muted
              : palette.muted
                  .withValues(alpha: palette.darkPanels ? 0.45 : 0.35),
        ),
      ),
    );
  }
}
