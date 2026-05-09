// Extracted from main.dart to keep mobile workspace sections maintainable.
part of '../../main.dart';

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
      color: _surface,
      padding: const EdgeInsets.fromLTRB(12, 8, 12, 12),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        mainAxisSize: MainAxisSize.min,
        children: [
          const Text(
            'Workspace panels',
            style: TextStyle(
              color: _muted,
              fontSize: 12,
              fontWeight: FontWeight.w700,
            ),
          ),
          const SizedBox(height: 8),
          _MobileWorkspaceExpansion(title: 'Project', child: projectPanel),
          _MobileWorkspaceExpansion(title: 'Review', child: reviewPanel),
          _MobileWorkspaceExpansion(
            title: 'Terminal output',
            child: terminalPanel,
          ),
        ],
      ),
    );
  }
}

class _MobileWorkspaceExpansion extends StatelessWidget {
  const _MobileWorkspaceExpansion({required this.title, required this.child});

  final String title;
  final Widget child;

  @override
  Widget build(BuildContext context) {
    return Card(
      color: _softGrey,
      margin: const EdgeInsets.only(bottom: 8),
      child: ExpansionTile(
        tilePadding: const EdgeInsets.symmetric(horizontal: 12),
        collapsedIconColor: _muted,
        iconColor: _blue,
        title: Text(
          title,
          style: const TextStyle(color: _text, fontSize: 13),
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
