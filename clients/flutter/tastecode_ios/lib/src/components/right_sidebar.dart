// Shared right-sidebar tab primitives. This keeps tab chrome and fallback
// selection reusable as workflow/plugin tabs grow.
part of '../../main.dart';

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
    this.subtitle,
    this.useCase,
    this.guide,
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
  final String? subtitle;
  final String? useCase;
  final String? guide;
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

bool hasOpenRightSidebarTabs<T>(List<RightSidebarTabDescriptor<T>> tabs) {
  return tabs.any((tab) => tab.visible);
}

class _RightSidebarTabStrip<T> extends StatelessWidget {
  const _RightSidebarTabStrip({
    required this.tabs,
    required this.onRestore,
    required this.onRefresh,
  });

  final List<RightSidebarTabDescriptor<T>> tabs;
  final ValueChanged<T> onRestore;
  final Future<void> Function() onRefresh;

  @override
  Widget build(BuildContext context) {
    final visibleTabs = tabs.where((tab) => tab.visible).toList();
    return Row(
      children: [
        const Icon(
          Icons.segment_outlined,
          size: 20,
          color: _muted,
        ),
        const SizedBox(width: 10),
        Expanded(
          child: SingleChildScrollView(
            scrollDirection: Axis.horizontal,
            child: Row(
              children: [
                for (var i = 0; i < visibleTabs.length; i += 1) ...[
                  if (i > 0) const SizedBox(width: 8),
                  _RightSidebarTabButton(
                    tab: visibleTabs[i],
                  ),
                ],
              ],
            ),
          ),
        ),
        const SizedBox(width: 8),
        _RightSidebarRestoreTabsButton<T>(
          tabs: tabs,
          onRestore: onRestore,
        ),
        IconButton(
          tooltip: 'Refresh diff',
          onPressed: onRefresh,
          icon: const Icon(Icons.refresh, size: 18, color: _muted),
        ),
        const Padding(
          padding: EdgeInsets.symmetric(horizontal: 8),
          child: Icon(
            Icons.open_in_full,
            size: 17,
            color: Color(0xff6f7787),
          ),
        ),
      ],
    );
  }
}

class _RightSidebarTabButton<T> extends StatelessWidget {
  const _RightSidebarTabButton({required this.tab});

  final RightSidebarTabDescriptor<T> tab;

  @override
  Widget build(BuildContext context) {
    return InkWell(
      borderRadius: BorderRadius.circular(11),
      onTap: tab.onTap,
      child: Container(
        padding: const EdgeInsets.symmetric(horizontal: 11, vertical: 7),
        decoration: BoxDecoration(
          color: tab.selected ? const Color(0xff242426) : Colors.transparent,
          borderRadius: BorderRadius.circular(11),
        ),
        child: Row(
          mainAxisSize: MainAxisSize.min,
          children: [
            Icon(tab.icon, size: 15, color: tab.selected ? _text : _muted),
            const SizedBox(width: 6),
            Text(
              tab.label,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: TextStyle(
                color: tab.selected ? _text : _muted,
                fontWeight: _appFontWeight,
                fontSize: 13,
              ),
            ),
            if (tab.closable && tab.onClose != null) ...[
              const SizedBox(width: 5),
              InkResponse(
                key: ValueKey('review-tab-close-${tab.label}'),
                radius: 12,
                onTap: tab.onClose,
                child: Icon(
                  Icons.close,
                  size: 13,
                  color: tab.selected ? _muted : const Color(0xff6f7787),
                ),
              ),
            ],
          ],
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
    final closedTabs = tabs.where((tab) => tab.canRestore).toList();
    final hasClosedTabs = closedTabs.isNotEmpty;
    return PopupMenuButton<T>(
      tooltip: hasClosedTabs ? 'Open closed tabs' : 'All default tabs open',
      enabled: hasClosedTabs,
      color: _surface,
      itemBuilder: (context) => [
        for (final tab in closedTabs)
          PopupMenuItem(
            value: tab.mode,
            onTap: () {
              tab.onRestore?.call();
              onRestore(tab.mode);
            },
            child: _ArtifactMenuRow(
              icon: tab.icon,
              label: tab.restoreLabel ?? 'Open ${tab.label}',
            ),
          ),
      ],
      child: Padding(
        padding: const EdgeInsets.all(8),
        child: Icon(
          Icons.add,
          size: 18,
          color: hasClosedTabs ? _muted : const Color(0xff4f596a),
        ),
      ),
    );
  }
}
