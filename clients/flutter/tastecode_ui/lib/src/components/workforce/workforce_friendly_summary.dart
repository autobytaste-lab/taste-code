// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of '../../tastecode_ui.dart';

enum _FriendlyAgentStatus { working, waiting, done, needsHelp, unknown }

class _FriendlyWorkforceAgentDisplay {
  const _FriendlyWorkforceAgentDisplay({
    required this.line,
    required this.name,
    required this.role,
    required this.status,
    required this.activity,
    required this.assistantMessage,
    required this.issue,
    required this.rawStatus,
  });

  final _WorkforceAgentLine line;
  final String name;
  final String role;
  final _FriendlyAgentStatus status;
  final String activity;
  final String assistantMessage;
  final String issue;
  final String rawStatus;

  RuntimeWorkforceAgent get agent => line.agent;
}

class _FriendlyWorkforceSummary {
  const _FriendlyWorkforceSummary({
    required this.headline,
    required this.countText,
    required this.agents,
    required this.working,
    required this.waiting,
    required this.done,
    required this.needsHelp,
    required this.unknown,
    required this.total,
  });

  final String headline;
  final String countText;
  final List<_FriendlyWorkforceAgentDisplay> agents;
  final int working;
  final int waiting;
  final int done;
  final int needsHelp;
  final int unknown;
  final int total;

  bool get hasAttention => needsHelp > 0;
}

class _FriendlyWorkforceSummaryCard extends StatelessWidget {
  const _FriendlyWorkforceSummaryCard({
    required this.workforce,
    this.onStopTeam,
    this.showActivityRows = true,
    this.showAgentChips = true,
  });

  final RuntimeWorkforce workforce;
  final ValueChanged<String>? onStopTeam;
  final bool showActivityRows;
  final bool showAgentChips;

  @override
  Widget build(BuildContext context) {
    final summary = _friendlyWorkforceSummary(workforce);
    final active = summary.working > 0 || workforce.hasActiveAgents;
    final stopTeamId = _activeWorkforceTeamId(workforce);
    final accent = summary.hasAttention
        ? tcRed
        : active
            ? tcBlue
            : tcGreen;
    return Semantics(
      container: true,
      label: '${summary.headline}, ${summary.countText}',
      child: Container(
        key: const ValueKey('conversation-workforce-card'),
        width: double.infinity,
        margin: const EdgeInsets.only(top: 4, bottom: 2),
        padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 8),
        decoration: BoxDecoration(
          color: context.tcPalette.surface.withValues(alpha: 0.64),
          borderRadius: BorderRadius.circular(12),
          border: Border.all(
            color: context.tcPalette.line.withValues(alpha: 0.45),
            width: 0.7,
          ),
        ),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Container(
                  width: 22,
                  height: 22,
                  decoration: BoxDecoration(
                    color: accent.withValues(alpha: 0.07),
                    shape: BoxShape.circle,
                  ),
                  child:
                      Icon(Icons.smart_toy_outlined, size: 13, color: accent),
                ),
                const SizedBox(width: 8),
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(
                        summary.headline,
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: TextStyle(
                          color: context.tcPalette.text,
                          fontSize: responsiveToolCallFontSize(context),
                          fontWeight: FontWeight.w700,
                        ),
                      ),
                      const SizedBox(height: 1),
                      Text(
                        summary.countText,
                        maxLines: 2,
                        overflow: TextOverflow.ellipsis,
                        style: TextStyle(
                          color: context.tcPalette.muted,
                          fontSize: responsiveToolCallFontSize(context) - 1,
                        ),
                      ),
                    ],
                  ),
                ),
              ],
            ),
            if (_workforceCoordinationProgressText(workforce).isNotEmpty) ...[
              const SizedBox(height: 7),
              _WorkforceCoordinationProgressLine(
                text: _workforceCoordinationProgressText(workforce),
                active: active,
                attention: summary.hasAttention,
              ),
            ],
            if (showAgentChips && summary.agents.isNotEmpty) ...[
              const SizedBox(height: 7),
              Wrap(
                spacing: 5,
                runSpacing: 5,
                children: [
                  for (final agent in summary.agents)
                    _FriendlyAgentChip(agent: agent),
                ],
              ),
            ],
            if (showActivityRows &&
                _friendlyActiveActivityRows(summary).isNotEmpty) ...[
              const SizedBox(height: 7),
              for (final agent in _friendlyActiveActivityRows(summary))
                _FriendlyAgentActivitySnippet(agent: agent),
            ],
            const SizedBox(height: 6),
            Wrap(
              spacing: 8,
              runSpacing: 4,
              crossAxisAlignment: WrapCrossAlignment.center,
              children: [
                TextButton.icon(
                  key: const ValueKey('conversation-workforce-details-button'),
                  onPressed: () => _showFriendlyTeamDetailsDialog(
                    context,
                    workforce,
                    summary,
                  ),
                  icon: const Icon(Icons.open_in_new, size: 13),
                  label: const Text('View team details'),
                  style: TextButton.styleFrom(
                    foregroundColor: context.tcPalette.muted,
                    textStyle: TextStyle(
                      fontSize: responsiveToolCallFontSize(context) - 1,
                      fontWeight: FontWeight.w600,
                    ),
                    visualDensity: VisualDensity.compact,
                    minimumSize: const Size(0, 28),
                    tapTargetSize: MaterialTapTargetSize.shrinkWrap,
                    padding: const EdgeInsets.symmetric(horizontal: 4),
                  ),
                ),
                if (active && onStopTeam != null)
                  TextButton.icon(
                    key: const ValueKey('conversation-workforce-stop-button'),
                    onPressed: stopTeamId.isEmpty
                        ? null
                        : () => onStopTeam?.call(stopTeamId),
                    icon: const Icon(Icons.stop_circle_outlined, size: 13),
                    label: const Text('Stop team'),
                    style: TextButton.styleFrom(
                      foregroundColor: tcRed,
                      textStyle: TextStyle(
                        fontSize: responsiveToolCallFontSize(context) - 1,
                        fontWeight: FontWeight.w700,
                      ),
                      visualDensity: VisualDensity.compact,
                      minimumSize: const Size(0, 28),
                      tapTargetSize: MaterialTapTargetSize.shrinkWrap,
                      padding: const EdgeInsets.symmetric(horizontal: 4),
                    ),
                  ),
              ],
            ),
          ],
        ),
      ),
    );
  }
}

class _WorkforceCoordinationProgressLine extends StatelessWidget {
  const _WorkforceCoordinationProgressLine({
    required this.text,
    required this.active,
    required this.attention,
  });

  final String text;
  final bool active;
  final bool attention;

  @override
  Widget build(BuildContext context) {
    final color = attention
        ? tcRed
        : active
            ? tcBlue
            : tcGreen;
    return Container(
      key: const ValueKey('conversation-workforce-coordination-progress'),
      width: double.infinity,
      padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 6),
      decoration: BoxDecoration(
        color: color.withValues(alpha: 0.05),
        borderRadius: BorderRadius.circular(10),
        border: Border.all(color: color.withValues(alpha: 0.12), width: 0.6),
      ),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Icon(
            active ? Icons.sync_rounded : Icons.fact_check_outlined,
            size: 13,
            color: color,
          ),
          const SizedBox(width: 6),
          Expanded(
            child: Text(
              text,
              maxLines: 3,
              overflow: TextOverflow.ellipsis,
              style: TextStyle(
                color: context.tcPalette.muted,
                fontSize: responsiveToolCallFontSize(context) - 1,
                height: 1.25,
              ),
            ),
          ),
        ],
      ),
    );
  }
}

class _FriendlyAgentChip extends StatelessWidget {
  const _FriendlyAgentChip({required this.agent});

  final _FriendlyWorkforceAgentDisplay agent;

  @override
  Widget build(BuildContext context) {
    final color = _friendlyStatusColor(agent.status);
    return Container(
      key: ValueKey('conversation-workforce-agent-${agent.agent.agentId}'),
      constraints: const BoxConstraints(maxWidth: 180),
      padding: const EdgeInsets.symmetric(horizontal: 7, vertical: 4),
      decoration: BoxDecoration(
        color: color.withValues(alpha: 0.04),
        borderRadius: BorderRadius.circular(999),
        border: Border.all(
          color: color.withValues(alpha: 0.14),
          width: 0.6,
        ),
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          if (agent.status == _FriendlyAgentStatus.working)
            const _WorkingPulse(size: 7, color: tcBlue)
          else
            Container(
              width: 6,
              height: 6,
              decoration: BoxDecoration(color: color, shape: BoxShape.circle),
            ),
          const SizedBox(width: 5),
          Flexible(
            child: Text(
              agent.name,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: TextStyle(
                color: context.tcPalette.text,
                fontSize: 11,
                fontWeight: FontWeight.w600,
              ),
              semanticsLabel: agent.name,
            ),
          ),
          const SizedBox(width: 4),
          Text(
            _friendlyAgentPanelStatusLabel(agent),
            style: TextStyle(color: color, fontSize: 10),
          ),
        ],
      ),
    );
  }
}

class _FriendlyAgentActivitySnippet extends StatelessWidget {
  const _FriendlyAgentActivitySnippet({required this.agent});

  final _FriendlyWorkforceAgentDisplay agent;

  @override
  Widget build(BuildContext context) {
    final color = _friendlyStatusColor(agent.status);
    final text = agent.issue.isNotEmpty ? agent.issue : agent.activity;
    if (text.trim().isEmpty) {
      return const SizedBox.shrink();
    }
    return Padding(
      key: ValueKey(
          'conversation-workforce-active-agent-${agent.agent.agentId}'),
      padding: const EdgeInsets.only(bottom: 3),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Icon(
            agent.status == _FriendlyAgentStatus.needsHelp
                ? Icons.warning_amber_rounded
                : Icons.bolt_rounded,
            size: 13,
            color: color,
          ),
          const SizedBox(width: 6),
          Expanded(
            child: Text(
              '${agent.name}: ${previewText(text, max: 110)}',
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: TextStyle(
                color: context.tcPalette.muted,
                fontSize: responsiveToolCallFontSize(context) - 1,
                height: 1.2,
              ),
            ),
          ),
        ],
      ),
    );
  }
}

Color _friendlyStatusColor(_FriendlyAgentStatus status) {
  switch (status) {
    case _FriendlyAgentStatus.working:
      return tcBlue;
    case _FriendlyAgentStatus.waiting:
      return tcYellow;
    case _FriendlyAgentStatus.done:
      return tcGreen;
    case _FriendlyAgentStatus.needsHelp:
      return tcRed;
    case _FriendlyAgentStatus.unknown:
      return tcMuted;
  }
}

Future<void> _showFriendlyTeamDetailsDialog(
  BuildContext context,
  RuntimeWorkforce workforce,
  _FriendlyWorkforceSummary summary,
) {
  final agents = summary.agents;
  return showDialog<void>(
    context: context,
    builder: (context) {
      final width = math.min(MediaQuery.of(context).size.width * 0.92, 760.0);
      return Dialog(
        backgroundColor: context.tcPalette.surface,
        insetPadding: const EdgeInsets.all(18),
        shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(18)),
        child: ConstrainedBox(
          constraints: BoxConstraints(maxWidth: width, maxHeight: 620),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Padding(
                padding: const EdgeInsets.fromLTRB(18, 16, 10, 12),
                child: Row(
                  children: [
                    Icon(Icons.smart_toy_outlined,
                        size: 18, color: context.tcPalette.text),
                    const SizedBox(width: 10),
                    Expanded(
                      child: Text(
                        'Team details',
                        style: TextStyle(
                          color: context.tcPalette.text,
                          fontSize: 16,
                          fontWeight: FontWeight.w800,
                        ),
                      ),
                    ),
                    IconButton(
                      tooltip: 'Close',
                      onPressed: () => Navigator.of(context).maybePop(),
                      icon: Icon(Icons.close,
                          color: context.tcPalette.muted, size: 18),
                    ),
                  ],
                ),
              ),
              Divider(height: 1, color: context.tcPalette.line),
              Flexible(
                child: SingleChildScrollView(
                  padding: const EdgeInsets.fromLTRB(18, 14, 18, 18),
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(
                        summary.headline,
                        style: TextStyle(
                          color: context.tcPalette.text,
                          fontSize: 14,
                          fontWeight: FontWeight.w800,
                        ),
                      ),
                      const SizedBox(height: 4),
                      Text(
                        summary.countText,
                        style: TextStyle(
                          color: context.tcPalette.muted,
                          fontSize: 12,
                        ),
                      ),
                      const SizedBox(height: 14),
                      for (final agent in agents) ...[
                        _FriendlyTeamDetailRow(agent: agent),
                        const SizedBox(height: 8),
                      ],
                      if (agents.isEmpty)
                        Text(
                          workforce.totalAgents > 0
                              ? 'Agent status details are still loading.'
                              : 'No agent details are available yet.',
                          style: TextStyle(
                              color: context.tcPalette.muted, fontSize: 12),
                        ),
                    ],
                  ),
                ),
              ),
            ],
          ),
        ),
      );
    },
  );
}
