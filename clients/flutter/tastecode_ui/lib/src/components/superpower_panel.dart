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
  final TextEditingController _transformerRequirementController =
      TextEditingController();

  @override
  void dispose() {
    _transformerRequirementController.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final milestones = widget.state.milestones.keys.isEmpty
        ? SuperpowerPanel.milestoneLabels.keys.toList()
        : SuperpowerPanel.milestoneLabels.keys
            .where((key) => widget.state.milestones.containsKey(key))
            .toList();
    return Container(
      color: _surface,
      child: ListView(
        padding: const EdgeInsets.all(16),
        children: [
          Row(
            children: [
              const Icon(Icons.bolt, color: _blue, size: 18),
              const SizedBox(width: 8),
              const Expanded(
                child: Text(
                  'Superpower',
                  style: TextStyle(
                    color: _text,
                    fontSize: 16,
                    fontWeight: FontWeight.w600,
                  ),
                ),
              ),
              IconButton(
                tooltip: 'Refresh',
                onPressed:
                    widget.busy ? null : () => unawaited(widget.onRefresh()),
                icon: const Icon(Icons.refresh, color: _muted, size: 18),
              ),
            ],
          ),
          const SizedBox(height: 12),
          _statusCard(),
          const SizedBox(height: 14),
          if (!widget.state.active) _startCard() else _activeActions(),
          const SizedBox(height: 14),
          for (final milestone in milestones) _milestoneTile(milestone),
          if (widget.state.specPath.trim().isNotEmpty ||
              widget.state.specCommit.trim().isNotEmpty) ...[
            const SizedBox(height: 14),
            _evidenceCard(),
          ],
          if (widget.state.lastError != null) ...[
            const SizedBox(height: 14),
            _warningCard(widget.state.lastError!),
          ],
          if (!widget.connected) ...[
            const SizedBox(height: 14),
            const Text(
              'Live updates disconnected. Use refresh to reload state.',
              style: TextStyle(color: _yellow, fontSize: 12),
            ),
          ],
        ],
      ),
    );
  }

  Widget _statusCard() {
    final state = widget.state;
    return Container(
      padding: const EdgeInsets.all(12),
      decoration: BoxDecoration(
        color: _softGrey,
        borderRadius: BorderRadius.circular(12),
        border: Border.all(color: _line),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(
            state.skill.isEmpty ? 'No active workflow' : state.skill,
            style: const TextStyle(color: _text, fontSize: 14),
          ),
          if (state.isTransformer) ...[
            const SizedBox(height: 6),
            const Text(
              'Mode: transformer',
              style: TextStyle(color: _blue, fontSize: 12),
            ),
          ],
          if (state.workflowStage.isNotEmpty) ...[
            const SizedBox(height: 6),
            Text(
              'Stage: ${state.workflowStage}',
              style: const TextStyle(color: _muted, fontSize: 12),
            ),
          ],
          if (state.requirement.isNotEmpty) ...[
            const SizedBox(height: 6),
            Text(
              'Requirement: ${state.requirement}',
              style: const TextStyle(color: _muted, fontSize: 12),
            ),
          ],
          const SizedBox(height: 6),
          Text(
            superpowerStatusLabel(state.status),
            style: TextStyle(
              color: state.status == 'cleared' ? _green : _blue,
              fontSize: 12,
            ),
          ),
          if (state.nextRequired.isNotEmpty) ...[
            const SizedBox(height: 6),
            Text(
              'Next: ${SuperpowerPanel.milestoneLabels[state.nextRequired] ?? state.nextRequired}',
              style: const TextStyle(color: _muted, fontSize: 12),
            ),
          ],
          if (state.isTransformer && state.autoClearSpecGate) ...[
            const SizedBox(height: 6),
            const Text(
              'Transformer auto-clears final spec review',
              style: TextStyle(color: _green, fontSize: 12),
            ),
          ],
        ],
      ),
    );
  }

  Widget _startCard() {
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

  Widget _milestoneTile(String milestone) {
    final state = widget.state;
    final done = state.milestones[milestone] == true;
    final enabled = canRequestSuperpowerMilestone(state, milestone) && !widget.busy;
    return ListTile(
      dense: true,
      contentPadding: EdgeInsets.zero,
      leading: Icon(
        done ? Icons.check_circle : Icons.radio_button_unchecked,
        color: done ? _green : _muted,
        size: 18,
      ),
      title: Text(
        SuperpowerPanel.milestoneLabels[milestone] ?? milestone,
        style: const TextStyle(color: _text, fontSize: 13),
      ),
      trailing: done
          ? null
          : TextButton(
              onPressed: enabled
                  ? () => unawaited(widget.onRequestMilestone(milestone))
                  : null,
              child: const Text('Mark complete'),
            ),
    );
  }

  Widget _evidenceCard() {
    final state = widget.state;
    return Text(
      [
        if (state.specPath.isNotEmpty) 'Spec: ${state.specPath}',
        if (state.specCommit.isNotEmpty) 'Commit: ${state.specCommit}',
      ].join('\n'),
      style: const TextStyle(color: _muted, fontSize: 12),
    );
  }

  Widget _warningCard(SuperpowerValidationError error) {
    return Container(
      padding: const EdgeInsets.all(10),
      decoration: BoxDecoration(
        color: const Color(0x22ff6b8a),
        borderRadius: BorderRadius.circular(10),
        border: Border.all(color: _red),
      ),
      child: Text(
        error.message,
        style: const TextStyle(color: _red, fontSize: 12),
      ),
    );
  }
}
