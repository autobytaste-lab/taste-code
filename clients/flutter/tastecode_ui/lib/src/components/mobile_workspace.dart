// Extracted from main.dart to keep mobile workspace sections maintainable.
part of '../tastecode_ui.dart';

class _MobileWorkspaceSections extends StatelessWidget {
  const _MobileWorkspaceSections({
    required this.projectPanel,
    required this.reviewPanel,
    required this.terminalPanel,
  });

  final Widget projectPanel;
  final Widget reviewPanel;
  final Widget terminalPanel;

  @override
  Widget build(BuildContext context) {
    return Container(
      color: tcSurface,
      padding: const EdgeInsets.fromLTRB(12, 8, 12, 12),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        mainAxisSize: MainAxisSize.min,
        children: [
          const Text(
            'Workspace panels',
            style: TextStyle(
              color: tcMuted,
              fontSize: 12,
              fontWeight: tcAppStrongFontWeight,
            ),
          ),
          const SizedBox(height: 8),
          _MobileWorkspaceExpansion(title: 'Project', child: projectPanel),
          _MobileWorkspaceExpansion(title: 'Review', child: reviewPanel),
          _MobileWorkspaceExpansion(
            title: 'Terminal output',
            badge: 'Read-only output',
            child: terminalPanel,
          ),
        ],
      ),
    );
  }
}

class _MobileWorkspaceExpansion extends StatelessWidget {
  const _MobileWorkspaceExpansion({
    required this.title,
    required this.child,
    this.badge = '',
  });

  final String title;
  final Widget child;
  final String badge;

  @override
  Widget build(BuildContext context) {
    return Card(
      color: tcSoftGrey,
      margin: const EdgeInsets.only(bottom: 8),
      child: ExpansionTile(
        tilePadding: const EdgeInsets.symmetric(horizontal: 12),
        collapsedIconColor: tcMuted,
        iconColor: tcBlue,
        title: Row(
          children: [
            Flexible(
              child: Text(
                title,
                overflow: TextOverflow.ellipsis,
                style: const TextStyle(color: tcText, fontSize: 13),
              ),
            ),
            if (badge.trim().isNotEmpty) ...[
              const SizedBox(width: 8),
              Flexible(
                child: Text(
                  badge,
                  overflow: TextOverflow.ellipsis,
                  style: const TextStyle(color: tcMuted, fontSize: 11),
                ),
              ),
            ],
          ],
        ),
        children: [
          SizedBox(
            height: math.min(MediaQuery.sizeOf(context).height * 0.55, 420),
            child: child,
          ),
        ],
      ),
    );
  }
}
