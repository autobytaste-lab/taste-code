part of '../../main.dart';

class SuperpowerPanel extends StatefulWidget {
  const SuperpowerPanel({
    super.key,
    required this.state,
    required this.connected,
    required this.busy,
    required this.onStart,
    this.onStartTransformer,
    required this.onRequestMilestone,
    required this.onApprove,
    required this.onRefresh,
  });

  final ProjectSuperpowerState state;
  final bool connected;
  final bool busy;
  final Future<void> Function() onStart;
  final Future<void> Function(String requirement)? onStartTransformer;
  final Future<void> Function(String milestone) onRequestMilestone;
  final Future<void> Function() onApprove;
  final Future<void> Function() onRefresh;

  static const milestoneLabels = <String, String>{
    'context_explored': 'Context explored',
    'visual_companion_decided': 'Visual companion decided',
    'clarifying_questions_complete': 'Clarifying questions complete',
    'approaches_proposed': 'Approaches proposed',
    'design_approved': 'Design approved',
    'spec_written': 'Spec written',
    'spec_committed': 'Spec committed',
    'spec_self_reviewed': 'Spec self-reviewed',
    'user_review_approved': 'User review approved',
    'writing_plans_ready': 'Writing plans ready',
  };

  @override
  State<SuperpowerPanel> createState() => _SuperpowerPanelState();
}

class _SuperpowerPanelState extends State<SuperpowerPanel> {
  bool _showAllMilestones = false;
  final TextEditingController _transformerRequirementController =
      TextEditingController();

  @override
  void dispose() {
    _transformerRequirementController.dispose();
    super.dispose();
  }

  List<String> _visibleMilestones() {
    if (widget.state.milestones.keys.isEmpty) {
      return SuperpowerPanel.milestoneLabels.keys.toList();
    }
    return SuperpowerPanel.milestoneLabels.keys
        .where((key) => widget.state.milestones.containsKey(key))
        .toList();
  }

  String _milestoneLabel(String milestone) {
    return SuperpowerPanel.milestoneLabels[milestone] ?? milestone;
  }

  @override
  Widget build(BuildContext context) {
    final milestones = _visibleMilestones();
    return ListView(
      padding: const EdgeInsets.fromLTRB(16, 14, 16, 18),
      children: [
        _headerRow(),
        const SizedBox(height: 14),
        _statusSummary(),
        const SizedBox(height: 14),
        if (!widget.state.active) _startActions() else _activeActions(),
        const SizedBox(height: 14),
        _currentMilestoneSection(),
        if (milestones.isNotEmpty) ...[
          const SizedBox(height: 6),
          TextButton.icon(
            style: TextButton.styleFrom(
              alignment: Alignment.centerLeft,
              padding: EdgeInsets.zero,
              foregroundColor: _muted,
            ),
            onPressed: () => setState(() {
              _showAllMilestones = !_showAllMilestones;
            }),
            icon: Icon(
              _showAllMilestones
                  ? Icons.expand_less_rounded
                  : Icons.expand_more_rounded,
              size: 18,
            ),
            label: Text(
                _showAllMilestones ? 'Hide milestones' : 'Show all milestones'),
          ),
          if (_showAllMilestones) ...[
            const SizedBox(height: 4),
            for (final milestone in milestones) _milestoneRow(milestone),
          ],
        ],
        if (widget.state.specPath.trim().isNotEmpty ||
            widget.state.specCommit.trim().isNotEmpty) ...[
          const SizedBox(height: 14),
          _evidenceRows(),
        ],
        if (widget.state.lastError != null) ...[
          const SizedBox(height: 14),
          _inlineWarning(
            widget.state.lastError!.message,
            color: _red,
            icon: Icons.warning_amber_rounded,
          ),
        ],
        if (!widget.connected) ...[
          const SizedBox(height: 14),
          _inlineWarning(
            'Live updates disconnected. Use refresh to reload state.',
            color: _yellow,
            icon: Icons.wifi_off_rounded,
          ),
        ],
      ],
    );
  }

  Widget _headerRow() {
    return Row(
      children: [
        const Icon(Icons.bolt, color: _blue, size: 18),
        const SizedBox(width: 8),
        const Expanded(
          child: Text(
            'Superpower',
            style: TextStyle(
              color: _text,
              fontSize: 16,
              fontWeight: _appStrongFontWeight,
            ),
          ),
        ),
        IconButton(
          tooltip: 'Refresh',
          onPressed: widget.busy ? null : () => unawaited(widget.onRefresh()),
          icon: const Icon(Icons.refresh, color: _muted, size: 18),
        ),
      ],
    );
  }

  Widget _statusSummary() {
    final state = widget.state;
    final details = <String>[
      superpowerStatusLabel(state.status),
      if (state.workflowStage.isNotEmpty) 'Stage: ${state.workflowStage}',
      if (state.isTransformer) 'Mode: transformer',
      if (state.requirement.isNotEmpty) 'Requirement: ${state.requirement}',
      if (state.isTransformer && state.autoClearSpecGate)
        'Transformer auto-clears final spec review',
    ];
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Text(
          state.skill.isEmpty ? 'No active workflow' : state.skill,
          style: const TextStyle(color: _text, fontSize: 14),
        ),
        const SizedBox(height: 6),
        for (final detail in details) ...[
          Text(
            detail,
            style: TextStyle(
              color: detail == 'Cleared' ||
                      detail == 'Transformer auto-clears final spec review'
                  ? _green
                  : detail == 'Active'
                      ? _blue
                      : _muted,
              fontSize: 12,
              height: 1.35,
            ),
          ),
          const SizedBox(height: 3),
        ],
      ],
    );
  }

  Widget _currentMilestoneSection() {
    final nextRequired = widget.state.nextRequired.trim();
    if (nextRequired.isEmpty) {
      return const Text(
        'No pending milestone',
        style: TextStyle(color: _muted, fontSize: 12),
      );
    }
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        const Text(
          'Current milestone',
          style: TextStyle(color: _muted, fontSize: 12),
        ),
        const SizedBox(height: 6),
        _milestoneRow(nextRequired, prominent: true),
      ],
    );
  }

  Widget _startActions() {
    final canStartTransformer = !widget.busy &&
        widget.onStartTransformer != null &&
        _transformerRequirementController.text.trim().isNotEmpty;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        ElevatedButton.icon(
          onPressed: widget.busy ? null : () => unawaited(widget.onStart()),
          icon: const Icon(Icons.play_arrow),
          label: const Text('Start brainstorming'),
        ),
        const SizedBox(height: 12),
        TextField(
          key: const ValueKey('superpower-transformer-requirement'),
          controller: _transformerRequirementController,
          enabled: !widget.busy,
          minLines: 1,
          maxLines: 3,
          style: const TextStyle(color: _text, fontSize: 13),
          decoration: const InputDecoration(
            labelText: 'Transformer requirement',
            hintText: 'Describe what Transformer mode should build',
            border: OutlineInputBorder(),
          ),
          onChanged: (_) => setState(() {}),
        ),
        const SizedBox(height: 8),
        OutlinedButton.icon(
          onPressed: canStartTransformer
              ? () => unawaited(widget.onStartTransformer!(
                    _transformerRequirementController.text.trim(),
                  ))
              : null,
          icon: const Icon(Icons.auto_awesome),
          label: const Text('Start Transformer mode'),
        ),
      ],
    );
  }

  Widget _activeActions() {
    final state = widget.state;
    final canApprove =
        state.nextRequired == 'user_review_approved' && !state.isTransformer;
    return Row(
      children: [
        Expanded(
          child: OutlinedButton(
            onPressed: canApprove && !widget.busy
                ? () => unawaited(widget.onApprove())
                : null,
            child: const Text('Approve review'),
          ),
        ),
      ],
    );
  }

  Widget _milestoneRow(String milestone, {bool prominent = false}) {
    final state = widget.state;
    final done = state.milestones[milestone] == true;
    final enabled =
        canRequestSuperpowerMilestone(state, milestone) && !widget.busy;
    return Padding(
      padding: EdgeInsets.symmetric(vertical: prominent ? 3 : 5),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.center,
        children: [
          Icon(
            done ? Icons.check_circle : Icons.radio_button_unchecked,
            color: done ? _green : _muted,
            size: 17,
          ),
          const SizedBox(width: 8),
          Expanded(
            child: Text(
              _milestoneLabel(milestone),
              style: TextStyle(
                color: prominent ? _text : _muted,
                fontSize: prominent ? 13 : 12,
                height: 1.3,
              ),
            ),
          ),
          if (!done)
            TextButton(
              style: TextButton.styleFrom(
                padding: const EdgeInsets.symmetric(horizontal: 6),
                minimumSize: const Size(0, 32),
                tapTargetSize: MaterialTapTargetSize.shrinkWrap,
              ),
              onPressed: enabled
                  ? () => unawaited(widget.onRequestMilestone(milestone))
                  : null,
              child: const Text('Mark complete'),
            ),
        ],
      ),
    );
  }

  Widget _evidenceRows() {
    final state = widget.state;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        if (state.specPath.isNotEmpty)
          Text(
            'Spec: ${state.specPath}',
            style: const TextStyle(color: _muted, fontSize: 12, height: 1.35),
          ),
        if (state.specCommit.isNotEmpty)
          Text(
            'Commit: ${state.specCommit}',
            style: const TextStyle(color: _muted, fontSize: 12, height: 1.35),
          ),
      ],
    );
  }

  Widget _inlineWarning(
    String message, {
    required Color color,
    required IconData icon,
  }) {
    return Row(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Icon(icon, color: color, size: 16),
        const SizedBox(width: 8),
        Expanded(
          child: Text(
            message,
            style: TextStyle(color: color, fontSize: 12, height: 1.35),
          ),
        ),
      ],
    );
  }
}
