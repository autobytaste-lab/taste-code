// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of '../../tastecode_ui.dart';

enum AutoByTastePanelTab {
  start,
  steps,
  details,
}

class AutoByTastePanel extends StatefulWidget {
  const AutoByTastePanel({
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

  final ProjectAutoByTasteState state;
  final bool connected;
  final bool busy;
  final Future<void> Function(String requirement) onStart;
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
  State<AutoByTastePanel> createState() => _AutoByTastePanelState();
}

class _AutoByTastePanelState extends State<AutoByTastePanel> {
  AutoByTastePanelTab _tab = AutoByTastePanelTab.start;
  bool _showAllMilestones = false;
  final TextEditingController _requirementController = TextEditingController();

  @override
  void dispose() {
    _requirementController.dispose();
    super.dispose();
  }

  List<String> _visibleMilestones() {
    if (widget.state.milestones.keys.isEmpty) {
      return AutoByTastePanel.milestoneLabels.keys.toList();
    }
    return AutoByTastePanel.milestoneLabels.keys
        .where((key) => widget.state.milestones.containsKey(key))
        .toList();
  }

  String _milestoneLabel(String milestone) {
    return AutoByTastePanel.milestoneLabels[milestone] ?? milestone;
  }

  @override
  Widget build(BuildContext context) {
    return ListView(
      padding: const EdgeInsets.fromLTRB(16, 14, 16, 18),
      children: [
        _headerRow(),
        const SizedBox(height: 10),
        _modeTabs(),
        const SizedBox(height: 16),
        if (_tab == AutoByTastePanelTab.start)
          _startTab()
        else if (_tab == AutoByTastePanelTab.steps)
          _stepsTab()
        else
          _detailsTab(),
        if (widget.state.lastError != null) ...[
          const SizedBox(height: 14),
          _inlineWarning(
            widget.state.lastError!.message,
            color: tcRed,
            icon: Icons.warning_amber_rounded,
          ),
        ],
        if (!widget.connected) ...[
          const SizedBox(height: 14),
          _inlineWarning(
            'Live updates disconnected. Use refresh to reload state.',
            color: context.tcPalette.text,
            icon: Icons.wifi_off_rounded,
          ),
        ],
      ],
    );
  }

  Widget _headerRow() {
    final stateLabel = autoByTasteStatusLabel(widget.state.status);
    return Row(
      children: [
        Icon(Icons.bolt, color: context.tcPalette.text, size: 18),
        const SizedBox(width: 8),
        Container(
          padding: const EdgeInsets.all(7),
          decoration: BoxDecoration(
            color: context.tcPalette.selectedFill,
            borderRadius: BorderRadius.circular(12),
          ),
          child:
              Icon(Icons.auto_awesome, color: context.tcPalette.text, size: 18),
        ),
        const SizedBox(width: 10),
        Expanded(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(
                'AutoByTaste',
                style: TextStyle(
                  color: context.tcPalette.text,
                  fontSize: 16,
                  fontWeight: tcAppStrongFontWeight,
                ),
              ),
              const SizedBox(height: 2),
              Text(
                widget.state.active
                    ? '$stateLabel · guided workflow'
                    : 'Guided help for better software work',
                style: TextStyle(
                  color: context.tcPalette.muted,
                  fontSize: 12,
                  height: 1.25,
                ),
              ),
            ],
          ),
        ),
        IconButton(
          tooltip: 'Refresh',
          onPressed: widget.busy ? null : () => unawaited(widget.onRefresh()),
          icon: Icon(Icons.refresh, color: context.tcPalette.muted, size: 18),
        ),
      ],
    );
  }

  Widget _modeTabs() {
    const tabs = [
      (AutoByTastePanelTab.start, Icons.play_arrow_rounded, 'Start'),
      (AutoByTastePanelTab.steps, Icons.checklist_rounded, 'Steps'),
      (AutoByTastePanelTab.details, Icons.info_outline_rounded, 'Details'),
    ];
    return SingleChildScrollView(
      scrollDirection: Axis.horizontal,
      child: Row(
        children: [
          for (final tab in tabs) ...[
            _AutoByTasteModeTab(
              selected: _tab == tab.$1,
              icon: tab.$2,
              label: tab.$3,
              onTap: () => setState(() {
                _tab = tab.$1;
              }),
            ),
            const SizedBox(width: 14),
          ],
        ],
      ),
    );
  }

  Widget _startTab() {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        if (widget.state.active) ...[
          _compactStatusSummary(),
          const SizedBox(height: 14),
        ],
        _plainIntro(),
        const SizedBox(height: 16),
        _startActions(),
        if (widget.state.active) ...[
          const SizedBox(height: 12),
          _activeActions(),
          const SizedBox(height: 16),
          _currentMilestoneSection(),
        ],
      ],
    );
  }

  Widget _compactStatusSummary() {
    final state = widget.state;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Text(
          state.skill.isEmpty ? 'No active workflow' : state.skill,
          style: TextStyle(color: context.tcPalette.text, fontSize: 14),
        ),
        const SizedBox(height: 5),
        Text(
          autoByTasteStatusLabel(state.status),
          style: TextStyle(
            color: state.status == 'active'
                ? context.tcPalette.text
                : state.status == 'cleared'
                    ? tcGreen
                    : tcMuted,
            fontSize: 12,
            height: 1.35,
          ),
        ),
      ],
    );
  }

  Widget _plainIntro() {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Text(
          'Tell TasteCode what you want. AutoByTaste slows the work down just enough to understand, plan, test, and review safely.',
          style: TextStyle(
              color: context.tcPalette.text, fontSize: 13, height: 1.38),
        ),
        const SizedBox(height: 10),
        const _AutoByTasteHintRow(
          icon: Icons.psychology_alt_outlined,
          text: 'Brainstorm first so the idea is clear.',
        ),
        const _AutoByTasteHintRow(
          icon: Icons.fact_check_outlined,
          text: 'Approve the design before coding starts.',
        ),
        const _AutoByTasteHintRow(
          icon: Icons.verified_outlined,
          text: 'Review and test the result before finishing.',
        ),
      ],
    );
  }

  Widget _stepsTab() {
    final milestones = _visibleMilestones();
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        _currentMilestoneSection(),
        if (milestones.isNotEmpty) ...[
          const SizedBox(height: 8),
          TextButton.icon(
            style: TextButton.styleFrom(
              alignment: Alignment.centerLeft,
              padding: EdgeInsets.zero,
              foregroundColor: context.tcPalette.muted,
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
            const SizedBox(height: 2),
            for (final milestone in milestones) _milestoneRow(milestone),
          ],
        ],
      ],
    );
  }

  Widget _detailsTab() {
    final state = widget.state;
    final details = <String>[
      autoByTasteStatusLabel(state.status),
      if (state.skill.isNotEmpty) 'Skill: ${state.skill}',
      if (state.workflowStage.isNotEmpty) 'Stage: ${state.workflowStage}',
      if (state.isTransformer) 'Mode: transformer',
      if (state.requirement.isNotEmpty) 'Requirement: ${state.requirement}',
      if (state.isTransformer && state.autoClearSpecGate)
        'Transformer auto-clears final spec review',
      if (state.message.isNotEmpty) state.message,
    ];
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Text(
          state.skill.isEmpty ? 'No active workflow' : state.skill,
          style: TextStyle(color: context.tcPalette.text, fontSize: 14),
        ),
        const SizedBox(height: 8),
        for (final detail in details) ...[
          Text(
            detail,
            style: TextStyle(
              color: detail == 'Cleared' ||
                      detail == 'Transformer auto-clears final spec review'
                  ? tcGreen
                  : detail == 'Active'
                      ? context.tcPalette.text
                      : tcMuted,
              fontSize: 12,
              height: 1.35,
            ),
          ),
          const SizedBox(height: 4),
        ],
        if (state.specPath.trim().isNotEmpty ||
            state.specCommit.trim().isNotEmpty) ...[
          const SizedBox(height: 10),
          _evidenceRows(),
        ],
        if (state.availableActions.isNotEmpty) ...[
          const SizedBox(height: 14),
          Text(
            'Available actions',
            style: TextStyle(color: context.tcPalette.muted, fontSize: 12),
          ),
          const SizedBox(height: 6),
          for (final action in state.availableActions)
            _actionInfoRow(action.label, action.description),
        ],
      ],
    );
  }

  Widget _currentMilestoneSection() {
    final nextRequired = widget.state.nextRequired.trim();
    if (nextRequired.isEmpty) {
      return Text(
        'No pending milestone',
        style: TextStyle(color: context.tcPalette.muted, fontSize: 12),
      );
    }
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Text(
          'Current milestone',
          style: TextStyle(color: context.tcPalette.muted, fontSize: 12),
        ),
        const SizedBox(height: 6),
        _milestoneRow(nextRequired, prominent: true),
      ],
    );
  }

  Widget _startActions() {
    final requirement = _requirementController.text.trim();
    final canStartTransformer = !widget.busy &&
        widget.onStartTransformer != null &&
        requirement.isNotEmpty;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Text(
          'Requirement',
          style: TextStyle(color: context.tcPalette.muted, fontSize: 12),
        ),
        const SizedBox(height: 6),
        TextField(
          key: const ValueKey('AutoByTaste-transformer-requirement'),
          controller: _requirementController,
          minLines: 1,
          maxLines: 3,
          style: TextStyle(color: context.tcPalette.text, fontSize: 13),
          decoration: const InputDecoration(
            labelText: 'What should TasteCode explore?',
            hintText: 'Example: make sign-in easier for customers',
            border: UnderlineInputBorder(),
          ),
          onChanged: (_) => setState(() {}),
        ),
        const SizedBox(height: 12),
        ElevatedButton.icon(
          onPressed:
              widget.busy ? null : () => unawaited(widget.onStart(requirement)),
          icon: const Icon(Icons.play_arrow),
          label: const Text('Start brainstorming'),
        ),
        const SizedBox(height: 8),
        OutlinedButton.icon(
          onPressed: canStartTransformer
              ? () => unawaited(widget.onStartTransformer!(
                    requirement,
                  ))
              : null,
          icon: const Icon(Icons.auto_awesome),
          label: const Text('Start Transformer mode'),
        ),
        const SizedBox(height: 6),
        Text(
          widget.state.active
              ? 'Add a new requirement or idea without leaving the active workflow.'
              : 'Guided build uses AutoByTaste rules automatically for planning and review.',
          style: TextStyle(
              color: context.tcPalette.muted, fontSize: 11.5, height: 1.3),
        ),
      ],
    );
  }

  Widget _activeActions() {
    final state = widget.state;
    final canApprove =
        state.nextRequired == 'user_review_approved' && !state.isTransformer;
    if (!canApprove) {
      return Text(
        'Workflow is active. Follow the current step below, or open Steps to see the checklist.',
        style: TextStyle(
            color: context.tcPalette.muted, fontSize: 12, height: 1.35),
      );
    }
    return Row(
      children: [
        Expanded(
          child: OutlinedButton(
            onPressed:
                !widget.busy ? () => unawaited(widget.onApprove()) : null,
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
        canRequestAutoByTasteMilestone(state, milestone) && !widget.busy;
    return Padding(
      padding: EdgeInsets.symmetric(vertical: prominent ? 3 : 5),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.center,
        children: [
          Icon(
            done ? Icons.check_circle : Icons.radio_button_unchecked,
            color: done ? tcGreen : tcMuted,
            size: 17,
          ),
          const SizedBox(width: 8),
          Expanded(
            child: Text(
              _milestoneLabel(milestone),
              style: TextStyle(
                color: prominent ? tcText : tcMuted,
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
            style: TextStyle(
                color: context.tcPalette.muted, fontSize: 12, height: 1.35),
          ),
        if (state.specCommit.isNotEmpty)
          Text(
            'Commit: ${state.specCommit}',
            style: TextStyle(
                color: context.tcPalette.muted, fontSize: 12, height: 1.35),
          ),
      ],
    );
  }

  Widget _actionInfoRow(String label, String description) {
    final text = description.trim().isEmpty ? label : '$label — $description';
    return Padding(
      padding: const EdgeInsets.only(bottom: 6),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Icon(Icons.arrow_right_rounded,
              color: context.tcPalette.muted, size: 16),
          const SizedBox(width: 4),
          Expanded(
            child: Text(
              text,
              style: TextStyle(
                  color: context.tcPalette.muted, fontSize: 12, height: 1.35),
            ),
          ),
        ],
      ),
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

class _AutoByTasteModeTab extends StatelessWidget {
  const _AutoByTasteModeTab({
    required this.selected,
    required this.icon,
    required this.label,
    required this.onTap,
  });

  final bool selected;
  final IconData icon;
  final String label;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    return InkWell(
      borderRadius: BorderRadius.circular(6),
      onTap: onTap,
      child: Padding(
        padding: const EdgeInsets.symmetric(vertical: 5),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            Row(
              mainAxisSize: MainAxisSize.min,
              children: [
                Icon(icon,
                    size: 15,
                    color: selected
                        ? context.tcPalette.text
                        : context.tcPalette.muted),
                const SizedBox(width: 6),
                Text(
                  label,
                  style: TextStyle(
                    color: selected ? tcText : tcMuted,
                    fontSize: 12,
                    fontWeight:
                        selected ? tcAppStrongFontWeight : tcAppFontWeight,
                  ),
                ),
              ],
            ),
            const SizedBox(height: 5),
            AnimatedContainer(
              duration: const Duration(milliseconds: 140),
              height: 1,
              width: selected ? 44 : 0,
              color: selected ? context.tcPalette.text : Colors.transparent,
            ),
          ],
        ),
      ),
    );
  }
}

class _AutoByTasteHintRow extends StatelessWidget {
  const _AutoByTasteHintRow({
    required this.icon,
    required this.text,
  });

  final IconData icon;
  final String text;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.only(bottom: 7),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Icon(icon, color: context.tcPalette.muted, size: 15),
          const SizedBox(width: 8),
          Expanded(
            child: Text(
              text,
              style: TextStyle(
                  color: context.tcPalette.muted, fontSize: 12, height: 1.3),
            ),
          ),
        ],
      ),
    );
  }
}
