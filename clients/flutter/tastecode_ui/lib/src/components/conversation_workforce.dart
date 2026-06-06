// Extracted from conversation.dart to keep conversation UI maintainable.
part of '../tastecode_ui.dart';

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
                    onPressed: () =>
                        onStopTeam?.call(_activeWorkforceTeamId(workforce)),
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

class _FriendlyTeamDetailRow extends StatefulWidget {
  const _FriendlyTeamDetailRow({required this.agent});

  final _FriendlyWorkforceAgentDisplay agent;

  @override
  State<_FriendlyTeamDetailRow> createState() => _FriendlyTeamDetailRowState();
}

class _FriendlyTeamDetailRowState extends State<_FriendlyTeamDetailRow> {
  bool _showTechnicalDetails = false;

  @override
  Widget build(BuildContext context) {
    final agent = widget.agent;
    final color = _friendlyStatusColor(agent.status);
    final activity =
        agent.issue.isNotEmpty ? agent.issue : agent.assistantMessage;
    final technicalDetails = _friendlyTechnicalDetails(agent.line);
    final hasAssistantMessages =
        _assistantWorkforceMessages(agent.agent, detail: true).isNotEmpty;
    return Container(
      width: double.infinity,
      padding: const EdgeInsets.all(10),
      decoration: BoxDecoration(
        color: color.withValues(alpha: 0.06),
        borderRadius: BorderRadius.circular(12),
        border: Border.all(color: color.withValues(alpha: 0.18)),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              Container(
                width: 24,
                height: 24,
                decoration: BoxDecoration(
                  color: color.withValues(alpha: 0.08),
                  borderRadius: BorderRadius.circular(8),
                  border: Border.all(color: color.withValues(alpha: 0.16)),
                ),
                child: Icon(
                  Icons.smart_toy_outlined,
                  size: 14,
                  color: color,
                ),
              ),
              const SizedBox(width: 9),
              Expanded(
                child: Text(
                  '${agent.name} · ${_friendlyAgentPanelStatusLabel(agent)}',
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(
                    color: context.tcPalette.text,
                    fontSize: 12,
                    fontWeight: FontWeight.w700,
                  ),
                ),
              ),
              if (hasAssistantMessages || agent.issue.isNotEmpty)
                IconButton(
                  tooltip: 'Open assistant messages',
                  visualDensity: VisualDensity.compact,
                  onPressed: () =>
                      _showAgentActivityDialog(context, agent.line),
                  icon: Icon(Icons.open_in_new,
                      color: context.tcPalette.muted, size: 16),
                ),
            ],
          ),
          if (activity.isNotEmpty) ...[
            const SizedBox(height: 3),
            Text(
              activity,
              maxLines: 2,
              overflow: TextOverflow.ellipsis,
              style: TextStyle(
                color: context.tcPalette.muted,
                fontSize: 11,
              ),
            ),
          ],
          if (agent.role.trim().isNotEmpty &&
              agent.role.trim() != agent.name.trim()) ...[
            const SizedBox(height: 3),
            Text(
              agent.role,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: TextStyle(
                color: context.tcPalette.muted,
                fontSize: 10.5,
              ),
            ),
          ],
          _FriendlyLanePreview(agent: agent.agent),
          if (technicalDetails.isNotEmpty) ...[
            const SizedBox(height: 6),
            InkWell(
              borderRadius: BorderRadius.circular(8),
              onTap: () => setState(
                () => _showTechnicalDetails = !_showTechnicalDetails,
              ),
              child: Padding(
                padding: const EdgeInsets.symmetric(vertical: 3),
                child: Row(
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    Icon(
                      _showTechnicalDetails
                          ? Icons.keyboard_arrow_down
                          : Icons.keyboard_arrow_right,
                      size: 15,
                      color: context.tcPalette.muted,
                    ),
                    const SizedBox(width: 3),
                    Text(
                      'Technical details',
                      style: TextStyle(
                        color: context.tcPalette.muted,
                        fontSize: 11,
                        fontWeight: FontWeight.w700,
                      ),
                    ),
                  ],
                ),
              ),
            ),
            if (_showTechnicalDetails) ...[
              const SizedBox(height: 4),
              Text(
                technicalDetails,
                style: TextStyle(
                  color: context.tcPalette.muted,
                  fontSize: 11,
                  height: 1.25,
                ),
              ),
            ],
          ],
        ],
      ),
    );
  }
}

class _WorkforceAgentCompactCard extends StatelessWidget {
  const _WorkforceAgentCompactCard({
    required this.agent,
  });

  final _FriendlyWorkforceAgentDisplay agent;

  @override
  Widget build(BuildContext context) {
    final color = _friendlyStatusColor(agent.status);
    final statusLabel = _friendlyAgentPanelStatusLabel(agent);
    final statusDetail = _friendlyAgentPanelStatusDetail(agent);
    final tokenUsage = _agentTokenUsageText(agent.agent);
    final assistantMessages =
        _assistantWorkforceMessages(agent.agent, detail: true);
    final canOpen = assistantMessages.isNotEmpty || agent.issue.isNotEmpty;
    return Semantics(
      button: canOpen,
      label: '${agent.name}, $statusLabel',
      child: InkWell(
        onTap: canOpen
            ? () => _showAgentActivityDialog(context, agent.line)
            : null,
        borderRadius: BorderRadius.circular(10),
        child: _WorkforceMonitorAgentSurface(
          key: ValueKey(
              'workforce-agent-running-surface-${agent.agent.agentId}'),
          active: agent.status == _FriendlyAgentStatus.working,
          activeColor: color,
          inactiveBaseColor: color.withValues(alpha: 0.045),
          inactiveBorderColor: color.withValues(alpha: 0.14),
          width: double.infinity,
          padding: const EdgeInsets.all(10),
          child: Row(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              _AnimatedWorkforceRobotIcon(
                active: agent.status == _FriendlyAgentStatus.working,
                color: color,
              ),
              const SizedBox(width: 9),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Row(
                      children: [
                        Expanded(
                          child: Text(
                            agent.name,
                            maxLines: 1,
                            overflow: TextOverflow.ellipsis,
                            style: TextStyle(
                              color: context.tcPalette.text,
                              fontSize: tcRightPanelBaseFontSize,
                              fontWeight: FontWeight.w800,
                            ),
                          ),
                        ),
                        const SizedBox(width: 8),
                        _FriendlyAgentStatusBadge(
                          label: statusLabel,
                          color: color,
                        ),
                      ],
                    ),
                    if (agent.role.trim().isNotEmpty &&
                        agent.role.trim() != agent.name.trim()) ...[
                      const SizedBox(height: 2),
                      Text(
                        agent.role,
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: TextStyle(
                          color: context.tcPalette.muted,
                          fontSize: tcRightPanelSmallFontSize,
                        ),
                      ),
                    ],
                    const SizedBox(height: 5),
                    Text(
                      statusDetail,
                      maxLines: 2,
                      overflow: TextOverflow.ellipsis,
                      style: TextStyle(
                        color: agent.issue.isNotEmpty
                            ? tcRed
                            : context.tcPalette.muted,
                        fontSize: tcRightPanelSmallFontSize,
                        height: 1.25,
                      ),
                    ),
                    if (tokenUsage.isNotEmpty) ...[
                      const SizedBox(height: 5),
                      Text(
                        tokenUsage,
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: TextStyle(
                          color: context.tcPalette.muted,
                          fontSize: 10.5,
                          fontWeight: FontWeight.w700,
                          height: 1.2,
                        ),
                      ),
                    ],
                  ],
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }
}

class _FriendlyAgentStatusBadge extends StatelessWidget {
  const _FriendlyAgentStatusBadge({
    required this.label,
    required this.color,
  });

  final String label;
  final Color color;

  @override
  Widget build(BuildContext context) {
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 7, vertical: 3),
      decoration: BoxDecoration(
        color: color.withValues(alpha: 0.06),
        borderRadius: BorderRadius.circular(999),
        border: Border.all(color: color.withValues(alpha: 0.18), width: 0.7),
      ),
      child: Text(
        label,
        maxLines: 1,
        overflow: TextOverflow.ellipsis,
        style: TextStyle(
          color: color,
          fontSize: 10,
          fontWeight: FontWeight.w700,
        ),
      ),
    );
  }
}

class _FriendlyLanePreview extends StatelessWidget {
  const _FriendlyLanePreview({required this.agent});

  final RuntimeWorkforceAgent agent;

  @override
  Widget build(BuildContext context) {
    final assistantMessages = _assistantWorkforceMessages(agent);
    final conversation = assistantMessages
        .skip(math.max(0, assistantMessages.length - 2))
        .toList(growable: false);
    if (conversation.isEmpty) {
      return const SizedBox.shrink();
    }
    return Padding(
      padding: const EdgeInsets.only(top: 6),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          for (final line in conversation)
            Text(
              previewText(line.text, max: 120),
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: TextStyle(color: context.tcPalette.muted, fontSize: 10.5),
            ),
        ],
      ),
    );
  }
}

String _friendlyTechnicalDetails(_WorkforceAgentLine line) {
  final agent = line.agent;
  final route = [agent.provider, agent.model]
      .where((value) => value.trim().isNotEmpty)
      .join(' · ');
  return [
    if (line.teamName.trim().isNotEmpty) line.teamName.trim(),
    if (agent.responsibility.trim().isNotEmpty) agent.responsibility.trim(),
    if (agent.status.trim().isNotEmpty) 'status: ${agent.status.trim()}',
    if (route.isNotEmpty) route,
  ].join('\n');
}

class _WorkforceAgentLine {
  const _WorkforceAgentLine({
    required this.agent,
    required this.teamName,
  });

  final RuntimeWorkforceAgent agent;
  final String teamName;
}

class _WorkforceMonitorPanel extends StatefulWidget {
  const _WorkforceMonitorPanel({
    required this.workforce,
    required this.active,
    required this.onStopTurn,
  });

  final RuntimeWorkforce workforce;
  final bool active;
  final VoidCallback onStopTurn;
  @override
  State<_WorkforceMonitorPanel> createState() => _WorkforceMonitorPanelState();
}

class _WorkforceMonitorPanelState extends State<_WorkforceMonitorPanel> {
  bool _expanded = true;
  bool _showAllRows = false;
  final Set<String> _expandedAgents = <String>{};

  @override
  Widget build(BuildContext context) {
    final rows = _workforceMonitorRows(widget.workforce);
    final counts = _WorkforceCounts.fromWorkforce(widget.workforce);
    final running = widget.active || counts.running > 0;
    final failed = counts.failed > 0;
    final behavior = workforceBehaviorSnapshot(widget.workforce);
    final titleColor = failed
        ? tcRed
        : running
            ? tcToolRunningText
            : tcToolDoneText;
    final summary = _workforceMonitorSummary(counts, behavior);
    final compact = isMobileLayout(context);
    final visibleRows = rows.length > 8 && !_showAllRows
        ? rows.take(8).toList(growable: false)
        : rows;
    final panel = Semantics(
      container: true,
      label:
          'Team agents, ${counts.running} running, ${counts.done} done, ${counts.failed} failed',
      child: AnimatedContainer(
        duration: const Duration(milliseconds: 180),
        curve: Curves.easeOutCubic,
        width: double.infinity,
        margin: EdgeInsets.zero,
        padding: EdgeInsets.all(compact ? 10 : 12),
        decoration: BoxDecoration(
          color: context.tcPalette.surface,
          borderRadius: BorderRadius.circular(16),
          border: Border.all(
            color: failed
                ? tcRed.withValues(alpha: 0.35)
                : running
                    ? tcBlue.withValues(alpha: 0.28)
                    : tcLine,
          ),
        ),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            InkWell(
              borderRadius: BorderRadius.circular(10),
              onTap: rows.isEmpty
                  ? null
                  : () => setState(() => _expanded = !_expanded),
              child: Row(
                children: [
                  Icon(Icons.smart_toy_outlined, size: 18, color: titleColor),
                  const SizedBox(width: 8),
                  Text(
                    'Team agents',
                    style: TextStyle(
                      color: titleColor,
                      fontSize: compact ? 12 : 13,
                      fontWeight: FontWeight.w700,
                    ),
                  ),
                  const SizedBox(width: 10),
                  Expanded(
                    child: Text(
                      summary,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: TextStyle(
                        color: context.tcPalette.muted,
                        fontSize: compact ? 11 : 12,
                      ),
                    ),
                  ),
                  if (running) ...[
                    const SizedBox(width: 8),
                    TextButton.icon(
                      onPressed: widget.onStopTurn,
                      icon: const Icon(Icons.stop_circle_outlined, size: 15),
                      label: const Text('Stop'),
                      style: TextButton.styleFrom(
                        foregroundColor: tcRed,
                        visualDensity: VisualDensity.compact,
                        padding: const EdgeInsets.symmetric(horizontal: 8),
                      ),
                    ),
                  ],
                  if (rows.isNotEmpty) ...[
                    const SizedBox(width: 4),
                    Icon(
                      _expanded
                          ? Icons.keyboard_arrow_up
                          : Icons.keyboard_arrow_down,
                      size: 18,
                      color: context.tcPalette.muted,
                    ),
                  ],
                ],
              ),
            ),
            if (_expanded && rows.isNotEmpty) ...[
              const SizedBox(height: 10),
              if (compact)
                for (final row in visibleRows)
                  _WorkforceMonitorCompactRow(
                    row: row,
                    expanded: _expandedAgents.contains(row.key),
                    onToggle: !_agentHasInlineTrace(row.agent)
                        ? null
                        : () => _toggleAgent(row.key),
                    onOpenDetails: row.agent.hasDetailActivity
                        ? () => _showAgentActivityDialog(context, row.line)
                        : null,
                  )
              else
                _WorkforceMonitorTable(
                  rows: visibleRows,
                  expandedAgentKeys: _expandedAgents,
                  onToggleAgent: _toggleAgent,
                ),
              if (rows.length > 8) ...[
                const SizedBox(height: 6),
                Align(
                  alignment: Alignment.centerLeft,
                  child: TextButton(
                    onPressed: () =>
                        setState(() => _showAllRows = !_showAllRows),
                    child: Text(
                      _showAllRows
                          ? 'Show fewer agents'
                          : 'Show all ${rows.length} agents',
                    ),
                  ),
                ),
              ],
            ],
          ],
        ),
      ),
    );
    return RepaintBoundary(child: panel);
  }

  void _toggleAgent(String key) {
    setState(() {
      if (!_expandedAgents.add(key)) {
        _expandedAgents.remove(key);
      }
    });
  }
}

class _WorkforceMonitorRow {
  const _WorkforceMonitorRow({
    required this.line,
    required this.key,
    required this.status,
    required this.issue,
    required this.activity,
    required this.route,
    required this.role,
  });

  final _WorkforceAgentLine line;
  final String key;
  final String status;
  final String issue;
  final String activity;
  final String route;
  final String role;

  RuntimeWorkforceAgent get agent => line.agent;
  String get teamName => line.teamName;
}

class _WorkforceMonitorTable extends StatelessWidget {
  const _WorkforceMonitorTable({
    required this.rows,
    required this.expandedAgentKeys,
    required this.onToggleAgent,
  });

  final List<_WorkforceMonitorRow> rows;
  final Set<String> expandedAgentKeys;
  final ValueChanged<String> onToggleAgent;

  @override
  Widget build(BuildContext context) {
    final showTeam = rows.any((row) => row.teamName.trim().isNotEmpty);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        _WorkforceMonitorHeaderRow(showTeam: showTeam),
        const SizedBox(height: 4),
        for (final row in rows)
          _WorkforceMonitorDesktopRow(
            row: row,
            showTeam: showTeam,
            expanded: expandedAgentKeys.contains(row.key),
            onToggle: !_agentHasInlineTrace(row.agent)
                ? null
                : () => onToggleAgent(row.key),
            onOpenDetails: row.agent.hasDetailActivity
                ? () => _showAgentActivityDialog(context, row.line)
                : null,
          ),
      ],
    );
  }
}

class _WorkforceMonitorHeaderRow extends StatelessWidget {
  const _WorkforceMonitorHeaderRow({required this.showTeam});

  final bool showTeam;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.symmetric(horizontal: 8),
      child: Row(
        children: [
          const Expanded(flex: 18, child: _WorkforceMonitorHeaderText('Agent')),
          const SizedBox(width: 8),
          const SizedBox(
              width: 86, child: _WorkforceMonitorHeaderText('Status')),
          const SizedBox(width: 8),
          if (showTeam) ...[
            const Expanded(
                flex: 14, child: _WorkforceMonitorHeaderText('Team')),
            const SizedBox(width: 8),
          ],
          const Expanded(flex: 16, child: _WorkforceMonitorHeaderText('Role')),
          const SizedBox(width: 8),
          const Expanded(
              flex: 24, child: _WorkforceMonitorHeaderText('Activity')),
          const SizedBox(width: 8),
          const Expanded(flex: 14, child: _WorkforceMonitorHeaderText('Route')),
        ],
      ),
    );
  }
}

class _WorkforceMonitorHeaderText extends StatelessWidget {
  const _WorkforceMonitorHeaderText(this.text);

  final String text;

  @override
  Widget build(BuildContext context) {
    return Text(
      text,
      maxLines: 1,
      overflow: TextOverflow.ellipsis,
      style: TextStyle(
        color: context.tcPalette.muted,
        fontSize: 10,
        fontWeight: FontWeight.w700,
        letterSpacing: 0.2,
      ),
    );
  }
}

class _WorkforceMonitorDesktopRow extends StatelessWidget {
  const _WorkforceMonitorDesktopRow({
    required this.row,
    required this.showTeam,
    required this.expanded,
    required this.onToggle,
    required this.onOpenDetails,
  });

  final _WorkforceMonitorRow row;
  final bool showTeam;
  final bool expanded;
  final VoidCallback? onToggle;
  final VoidCallback? onOpenDetails;

  @override
  Widget build(BuildContext context) {
    return Semantics(
      button: onOpenDetails != null || onToggle != null,
      label:
          'Agent ${row.agent.displayName}, ${row.status}, activity: ${row.activity}',
      child: Padding(
        padding: const EdgeInsets.only(bottom: 5),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            InkWell(
              onTap: onOpenDetails ?? onToggle,
              borderRadius: BorderRadius.circular(10),
              child: _WorkforceMonitorAgentSurface(
                key: ValueKey('workforce-agent-running-surface-${row.key}'),
                active: isActiveWorkforceStatus(row.status),
                padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 7),
                child: Row(
                  children: [
                    Expanded(
                      flex: 18,
                      child: Row(
                        children: [
                          _AgentStatusDot(status: row.status),
                          const SizedBox(width: 8),
                          Expanded(
                            child: Text(
                              row.agent.displayName,
                              maxLines: 1,
                              overflow: TextOverflow.ellipsis,
                              style: TextStyle(
                                color: isActiveWorkforceStatus(row.status)
                                    ? tcToolRunningText
                                    : workforceStatusColor(row.status),
                                fontSize: 12,
                                fontWeight: FontWeight.w700,
                              ),
                            ),
                          ),
                        ],
                      ),
                    ),
                    const SizedBox(width: 8),
                    SizedBox(
                        width: 86,
                        child: _WorkforceStatusPill(status: row.status)),
                    const SizedBox(width: 8),
                    if (showTeam) ...[
                      Expanded(
                          flex: 14, child: _WorkforceMonitorCell(row.teamName)),
                      const SizedBox(width: 8),
                    ],
                    Expanded(flex: 16, child: _WorkforceMonitorCell(row.role)),
                    const SizedBox(width: 8),
                    Expanded(
                      flex: 24,
                      child: _WorkforceMonitorCell(
                        row.issue.isNotEmpty ? row.issue : row.activity,
                        color: row.issue.isNotEmpty ? tcRed : tcMuted,
                      ),
                    ),
                    const SizedBox(width: 8),
                    Expanded(flex: 14, child: _WorkforceMonitorCell(row.route)),
                    if (onToggle != null) ...[
                      const SizedBox(width: 4),
                      InkWell(
                        onTap: onToggle,
                        borderRadius: BorderRadius.circular(999),
                        child: Padding(
                          padding: const EdgeInsets.all(2),
                          child: Icon(
                            expanded
                                ? Icons.keyboard_arrow_up
                                : Icons.keyboard_arrow_down,
                            size: 16,
                            color: context.tcPalette.muted,
                          ),
                        ),
                      ),
                    ],
                    if (onOpenDetails != null) ...[
                      const SizedBox(width: 4),
                      Tooltip(
                        message: 'View full activity',
                        child: InkWell(
                          onTap: onOpenDetails,
                          borderRadius: BorderRadius.circular(999),
                          child: Padding(
                            padding: const EdgeInsets.all(2),
                            child: Icon(
                              Icons.open_in_full,
                              size: 15,
                              color: context.tcPalette.muted,
                            ),
                          ),
                        ),
                      ),
                    ],
                  ],
                ),
              ),
            ),
            if (expanded && _agentHasInlineTrace(row.agent)) ...[
              const SizedBox(height: 5),
              Padding(
                padding: const EdgeInsets.only(left: 24, right: 8),
                child: _AgentActivityTrace(agent: row.agent),
              ),
            ],
          ],
        ),
      ),
    );
  }
}

class _WorkforceMonitorCompactRow extends StatelessWidget {
  const _WorkforceMonitorCompactRow({
    required this.row,
    required this.expanded,
    required this.onToggle,
    required this.onOpenDetails,
  });

  final _WorkforceMonitorRow row;
  final bool expanded;
  final VoidCallback? onToggle;
  final VoidCallback? onOpenDetails;

  @override
  Widget build(BuildContext context) {
    final meta = [
      row.teamName,
      row.role,
      row.route,
    ].where((value) => value.trim().isNotEmpty).join(' · ');
    return Padding(
      padding: const EdgeInsets.only(bottom: 7),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          InkWell(
            onTap: onOpenDetails ?? onToggle,
            borderRadius: BorderRadius.circular(10),
            child: _WorkforceMonitorAgentSurface(
              key: ValueKey('workforce-agent-running-surface-${row.key}'),
              active: isActiveWorkforceStatus(row.status),
              padding: const EdgeInsets.all(9),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Row(
                    children: [
                      _AgentStatusDot(status: row.status),
                      const SizedBox(width: 8),
                      Expanded(
                        child: Text(
                          row.agent.displayName,
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: TextStyle(
                            color: isActiveWorkforceStatus(row.status)
                                ? tcToolRunningText
                                : workforceStatusColor(row.status),
                            fontSize: 12,
                            fontWeight: FontWeight.w700,
                          ),
                        ),
                      ),
                      const SizedBox(width: 8),
                      _WorkforceStatusPill(status: row.status),
                      if (onToggle != null) ...[
                        const SizedBox(width: 4),
                        InkWell(
                          onTap: onToggle,
                          borderRadius: BorderRadius.circular(999),
                          child: Padding(
                            padding: const EdgeInsets.all(2),
                            child: Icon(
                              expanded
                                  ? Icons.keyboard_arrow_up
                                  : Icons.keyboard_arrow_down,
                              size: 16,
                              color: context.tcPalette.muted,
                            ),
                          ),
                        ),
                      ],
                      if (onOpenDetails != null) ...[
                        const SizedBox(width: 4),
                        Tooltip(
                          message: 'View full activity',
                          child: InkWell(
                            onTap: onOpenDetails,
                            borderRadius: BorderRadius.circular(999),
                            child: Padding(
                              padding: const EdgeInsets.all(2),
                              child: Icon(
                                Icons.open_in_full,
                                size: 15,
                                color: context.tcPalette.muted,
                              ),
                            ),
                          ),
                        ),
                      ],
                    ],
                  ),
                  if (row.activity.isNotEmpty || row.issue.isNotEmpty) ...[
                    const SizedBox(height: 5),
                    Text(
                      row.issue.isNotEmpty ? row.issue : row.activity,
                      maxLines: 2,
                      overflow: TextOverflow.ellipsis,
                      style: TextStyle(
                        color: row.issue.isNotEmpty ? tcRed : tcMuted,
                        fontSize: 11,
                      ),
                    ),
                  ],
                  if (meta.isNotEmpty) ...[
                    const SizedBox(height: 4),
                    Text(
                      meta,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: TextStyle(
                          color: context.tcPalette.muted, fontSize: 10),
                    ),
                  ],
                ],
              ),
            ),
          ),
          if (expanded && _agentHasInlineTrace(row.agent)) ...[
            const SizedBox(height: 5),
            Padding(
              padding: const EdgeInsets.only(left: 12, right: 4),
              child: _AgentActivityTrace(agent: row.agent),
            ),
          ],
        ],
      ),
    );
  }
}

class _AnimatedWorkforceRobotIcon extends StatefulWidget {
  const _AnimatedWorkforceRobotIcon({
    required this.active,
    required this.color,
  });

  final bool active;
  final Color color;

  @override
  State<_AnimatedWorkforceRobotIcon> createState() =>
      _AnimatedWorkforceRobotIconState();
}

class _AnimatedWorkforceRobotIconState
    extends State<_AnimatedWorkforceRobotIcon>
    with SingleTickerProviderStateMixin {
  late final AnimationController _controller;

  @override
  void initState() {
    super.initState();
    _controller = AnimationController(
      vsync: this,
      duration: const Duration(milliseconds: 1100),
    );
    if (widget.active) {
      _controller.repeat(reverse: true);
    }
  }

  @override
  void didUpdateWidget(covariant _AnimatedWorkforceRobotIcon oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (widget.active && !_controller.isAnimating) {
      _controller.repeat(reverse: true);
    } else if (!widget.active && _controller.isAnimating) {
      _controller.stop();
      _controller.value = 0;
    }
  }

  @override
  void dispose() {
    _controller.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    return SizedBox(
      width: 30,
      height: 30,
      child: AnimatedBuilder(
        animation: _controller,
        builder: (context, _) {
          final motion = widget.active ? _controller.value : 0.0;
          final lift = -1.5 * motion;
          final tilt = (motion - 0.5) * 0.08;
          final glow = widget.active ? 0.11 + (motion * 0.09) : 0.08;
          return Container(
            key: widget.active
                ? const ValueKey('workforce-agent-running-robot')
                : null,
            decoration: BoxDecoration(
              color: widget.color.withValues(alpha: glow),
              borderRadius: BorderRadius.circular(9),
              border: widget.active
                  ? Border.all(
                      color: widget.color.withValues(alpha: 0.2),
                      width: 0.7,
                    )
                  : null,
              boxShadow: widget.active
                  ? [
                      BoxShadow(
                        color: widget.color
                            .withValues(alpha: 0.12 + motion * 0.08),
                        blurRadius: 8 + motion * 3,
                        spreadRadius: 0.5,
                      ),
                    ]
                  : null,
            ),
            child: Transform.translate(
              offset: Offset(0, lift),
              child: Transform.rotate(
                angle: tilt,
                child: Icon(
                  Icons.smart_toy_outlined,
                  size: 17,
                  color: widget.color,
                ),
              ),
            ),
          );
        },
      ),
    );
  }
}

class _WorkforceMonitorAgentSurface extends StatefulWidget {
  const _WorkforceMonitorAgentSurface({
    super.key,
    required this.active,
    required this.padding,
    required this.child,
    this.activeColor = tcBlue,
    this.inactiveBaseColor,
    this.inactiveBorderColor,
    this.width,
  });

  final bool active;
  final EdgeInsetsGeometry padding;
  final Widget child;
  final Color activeColor;
  final Color? inactiveBaseColor;
  final Color? inactiveBorderColor;
  final double? width;

  @override
  State<_WorkforceMonitorAgentSurface> createState() =>
      _WorkforceMonitorAgentSurfaceState();
}

class _WorkforceMonitorAgentSurfaceState
    extends State<_WorkforceMonitorAgentSurface>
    with SingleTickerProviderStateMixin {
  late final AnimationController _controller;

  @override
  void initState() {
    super.initState();
    _controller = AnimationController(
      vsync: this,
      duration: const Duration(milliseconds: 1450),
    );
    if (widget.active) {
      _controller.repeat();
    }
  }

  @override
  void didUpdateWidget(covariant _WorkforceMonitorAgentSurface oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (widget.active && !_controller.isAnimating) {
      _controller.repeat();
    } else if (!widget.active && _controller.isAnimating) {
      _controller.stop();
      _controller.value = 0;
    }
  }

  @override
  void dispose() {
    _controller.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final radius = BorderRadius.circular(10);
    final borderColor = widget.active
        ? widget.activeColor.withValues(alpha: 0.32)
        : widget.inactiveBorderColor ?? tcLine.withValues(alpha: 0.75);
    final baseColor = widget.active
        ? widget.activeColor.withValues(alpha: 0.055)
        : widget.inactiveBaseColor ?? Colors.black.withValues(alpha: 0.08);
    return ClipRRect(
      borderRadius: radius,
      child: Stack(
        children: [
          AnimatedContainer(
            duration: const Duration(milliseconds: 180),
            curve: Curves.easeOutCubic,
            width: widget.width,
            padding: widget.padding,
            decoration: BoxDecoration(
              color: baseColor,
              borderRadius: radius,
              border: Border.all(color: borderColor),
            ),
            child: widget.child,
          ),
          if (widget.active)
            Positioned.fill(
              key: const ValueKey('workforce-agent-running-shimmer'),
              child: IgnorePointer(
                child: AnimatedBuilder(
                  animation: _controller,
                  builder: (context, _) {
                    return Align(
                      alignment:
                          Alignment(-1.45 + (_controller.value * 2.9), 0),
                      child: FractionallySizedBox(
                        widthFactor: 0.34,
                        heightFactor: 1,
                        child: DecoratedBox(
                          decoration: BoxDecoration(
                            gradient: LinearGradient(
                              begin: Alignment.centerLeft,
                              end: Alignment.centerRight,
                              colors: [
                                Colors.white.withValues(alpha: 0),
                                Colors.white.withValues(alpha: 0.13),
                                widget.activeColor.withValues(alpha: 0.08),
                                Colors.white.withValues(alpha: 0),
                              ],
                              stops: const [0, 0.44, 0.58, 1],
                            ),
                          ),
                        ),
                      ),
                    );
                  },
                ),
              ),
            ),
        ],
      ),
    );
  }
}

class _WorkforceMonitorCell extends StatelessWidget {
  const _WorkforceMonitorCell(this.text, {this.color = tcMuted});

  final String text;
  final Color color;

  @override
  Widget build(BuildContext context) {
    return Text(
      text.trim().isEmpty ? '—' : text.trim(),
      maxLines: 1,
      overflow: TextOverflow.ellipsis,
      style: TextStyle(color: color, fontSize: 11),
    );
  }
}

List<_WorkforceMonitorRow> _workforceMonitorRows(RuntimeWorkforce workforce) {
  final lines = _workforceAgentLines(workforce);
  return [
    for (final line in lines)
      _WorkforceMonitorRow(
        line: line,
        key: '${line.teamName}:${line.agent.agentId}:${line.agent.displayName}',
        status: normalizeWorkforceStatus(line.agent.status),
        issue: _agentIssueText(line.agent),
        activity: _agentActivityText(line.agent),
        route: [line.agent.provider, line.agent.model]
            .where((value) => value.trim().isNotEmpty)
            .join(' · '),
        role: line.agent.responsibility.trim(),
      ),
  ];
}

String _agentActivityText(RuntimeWorkforceAgent agent) {
  final assistantMessage = _latestAssistantWorkforceMessage(agent);
  if (assistantMessage.isNotEmpty) {
    return assistantMessage;
  }
  if (agent.displayActivity.trim().isNotEmpty) {
    return agent.displayActivity.trim();
  }
  if (agent.conversation.isNotEmpty) {
    final assistantMessages = _assistantWorkforceMessages(agent);
    if (assistantMessages.isNotEmpty) {
      return assistantMessages.last.text.trim().replaceAll(RegExp(r'\s+'), ' ');
    }
  }
  if (agent.derivedState.trim().isNotEmpty) {
    return agent.derivedState.trim();
  }
  return '';
}

String _agentTokenUsageText(RuntimeWorkforceAgent agent) {
  final usage = agent.usage;
  if (usage.isEmpty) {
    return '';
  }
  final parts = <String>[
    if (usage.inputTokens > 0)
      'Input ${formatContextTokens(usage.inputTokens)}',
    if (usage.outputTokens > 0)
      'Output ${formatContextTokens(usage.outputTokens)}',
  ];
  return parts.join(' · ');
}

List<RuntimeWorkforceConversationLine> _assistantWorkforceMessages(
  RuntimeWorkforceAgent agent, {
  bool detail = false,
}) {
  final source = detail
      ? agent.detailConversation
      : agent.conversation.isNotEmpty
          ? agent.conversation
          : agent.fullConversation;
  final messages = source
      .where((line) => _isAssistantWorkforceMessage(line))
      .toList(growable: false);
  if (messages.isNotEmpty || detail || agent.fullConversation.isEmpty) {
    return messages;
  }
  return agent.fullConversation
      .where((line) => _isAssistantWorkforceMessage(line))
      .toList(growable: false);
}

String _latestAssistantWorkforceMessage(RuntimeWorkforceAgent agent) {
  final messages = _assistantWorkforceMessages(agent);
  if (messages.isEmpty) {
    return '';
  }
  return messages.last.text.trim().replaceAll(RegExp(r'\s+'), ' ');
}

bool _isAssistantWorkforceMessage(RuntimeWorkforceConversationLine line) {
  final role = line.role.trim().toLowerCase().replaceAll('-', '_');
  return role == 'assistant' || role == 'asst';
}

String _workforceMonitorSummary(_WorkforceCounts counts, String behavior) {
  final parts = <String>[
    '${counts.total} agents',
    if (counts.running > 0) '${counts.running} running',
    if (counts.done > 0) '${counts.done} done',
    if (counts.failed > 0) '${counts.failed} failed',
    if (behavior.trim().isNotEmpty) behavior.trim(),
  ];
  return parts.join(' · ');
}

class _WorkforceAgentLineView extends StatefulWidget {
  const _WorkforceAgentLineView({required this.line});

  final _WorkforceAgentLine line;

  @override
  State<_WorkforceAgentLineView> createState() =>
      _WorkforceAgentLineViewState();
}

class _WorkforceAgentLineViewState extends State<_WorkforceAgentLineView> {
  bool _conversationExpanded = false;

  @override
  Widget build(BuildContext context) {
    final line = widget.line;
    final agent = line.agent;
    final color = workforceStatusColor(agent.status);
    final detail = _agentDetailText(line);
    final issue = _agentIssueText(agent);
    final latest = agent.conversation.isEmpty
        ? ''
        : agent.conversation.last.text.trim().replaceAll(RegExp(r'\s+'), ' ');
    final hasConversation = agent.conversation.isNotEmpty;
    return Padding(
      padding: const EdgeInsets.only(bottom: 4),
      child: Column(
        children: [
          InkWell(
            onTap: agent.hasDetailActivity
                ? () => _showAgentActivityDialog(context, line)
                : null,
            borderRadius: BorderRadius.circular(6),
            child: Row(
              children: [
                const SizedBox(width: 24),
                _AgentStatusDot(status: agent.status),
                const SizedBox(width: 7),
                Expanded(
                  child: Text(
                    agent.displayName,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: TextStyle(
                      color: isActiveWorkforceStatus(agent.status)
                          ? tcToolRunningText
                          : color,
                      fontSize: responsiveToolCallFontSize(context),
                      fontWeight: tcAppFontWeight,
                    ),
                  ),
                ),
                if (agent.activity.trim().isNotEmpty) ...[
                  const SizedBox(width: 8),
                  Flexible(
                    child: Text(
                      agent.activity.trim(),
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: TextStyle(
                        color: context.tcPalette.muted,
                        fontSize: responsiveToolCallFontSize(context),
                      ),
                    ),
                  ),
                ],
                if (hasConversation) ...[
                  const SizedBox(width: 4),
                  InkWell(
                    onTap: () {
                      setState(() {
                        _conversationExpanded = !_conversationExpanded;
                      });
                    },
                    borderRadius: BorderRadius.circular(999),
                    child: Padding(
                      padding: const EdgeInsets.all(2),
                      child: Icon(
                        _conversationExpanded
                            ? Icons.keyboard_arrow_up
                            : Icons.keyboard_arrow_down,
                        size: 15,
                        color: context.tcPalette.muted,
                      ),
                    ),
                  ),
                ],
                if (agent.hasDetailActivity) ...[
                  const SizedBox(width: 4),
                  Tooltip(
                    message: 'View full activity',
                    child: Icon(
                      Icons.open_in_full,
                      size: 14,
                      color: context.tcPalette.muted,
                    ),
                  ),
                ],
                const SizedBox(width: 8),
                _WorkforceStatusPill(status: agent.status),
              ],
            ),
          ),
          if (issue.isNotEmpty)
            Padding(
              padding: const EdgeInsets.only(left: 47, top: 2),
              child: Row(
                children: [
                  const Icon(Icons.error_outline, size: 12, color: tcRed),
                  const SizedBox(width: 5),
                  Expanded(
                    child: Text(
                      issue,
                      maxLines: 2,
                      overflow: TextOverflow.ellipsis,
                      style: const TextStyle(color: tcRed, fontSize: 10),
                    ),
                  ),
                ],
              ),
            ),
          if (_conversationExpanded && hasConversation) ...[
            const SizedBox(height: 4),
            Padding(
              padding: const EdgeInsets.only(left: 47),
              child: _AgentConversationTrace(lines: agent.conversation),
            ),
          ],
          if (detail.isNotEmpty || latest.isNotEmpty)
            Padding(
              padding: const EdgeInsets.only(left: 47, top: 2),
              child: Row(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  if (detail.isNotEmpty)
                    Flexible(
                      child: Text(
                        detail,
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: TextStyle(
                            color: context.tcPalette.muted, fontSize: 10),
                      ),
                    ),
                  if (detail.isNotEmpty && latest.isNotEmpty)
                    Text(
                      ' · ',
                      style: TextStyle(
                          color: context.tcPalette.muted, fontSize: 10),
                    ),
                  if (latest.isNotEmpty)
                    Expanded(
                      child: Text(
                        latest,
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: TextStyle(
                            color: context.tcPalette.muted, fontSize: 10),
                      ),
                    ),
                ],
              ),
            ),
        ],
      ),
    );
  }
}

Future<void> _showAgentActivityDialog(
  BuildContext context,
  _WorkforceAgentLine line,
) {
  final agent = line.agent;
  final conversation = _assistantWorkforceMessages(agent, detail: true);
  final meta = [
    if (line.teamName.trim().isNotEmpty) line.teamName.trim(),
    if (agent.responsibility.trim().isNotEmpty) agent.responsibility.trim(),
  ].join(' · ');
  return showDialog<void>(
    context: context,
    builder: (context) {
      final width = math.min(MediaQuery.of(context).size.width * 0.92, 860.0);
      final height = math.min(MediaQuery.of(context).size.height * 0.86, 720.0);
      return Dialog(
        backgroundColor: context.tcPalette.surface,
        insetPadding: const EdgeInsets.all(18),
        shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(18)),
        child: SizedBox(
          width: width,
          height: height,
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Padding(
                padding: const EdgeInsets.fromLTRB(18, 16, 10, 12),
                child: Row(
                  children: [
                    _AgentStatusDot(status: agent.status),
                    const SizedBox(width: 10),
                    Expanded(
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Text(
                            _friendlyAgentName(
                              agent,
                              fallbackRole:
                                  _friendlyWorkforceRole(agent.responsibility),
                            ),
                            maxLines: 1,
                            overflow: TextOverflow.ellipsis,
                            style: TextStyle(
                              color: isActiveWorkforceStatus(agent.status)
                                  ? tcToolRunningText
                                  : workforceStatusColor(agent.status),
                              fontSize: 16,
                              fontWeight: FontWeight.w800,
                            ),
                          ),
                          if (meta.isNotEmpty) ...[
                            const SizedBox(height: 3),
                            Text(
                              meta,
                              maxLines: 1,
                              overflow: TextOverflow.ellipsis,
                              style: TextStyle(
                                  color: context.tcPalette.muted, fontSize: 12),
                            ),
                          ],
                        ],
                      ),
                    ),
                    const SizedBox(width: 8),
                    _WorkforceStatusPill(status: agent.status),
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
              Expanded(
                child: SingleChildScrollView(
                  padding: const EdgeInsets.fromLTRB(18, 14, 18, 18),
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      if (_agentIssueText(agent).isNotEmpty)
                        _AgentDetailSection(
                          title: 'Issue',
                          child: SelectableText(
                            _agentIssueText(agent),
                            style: const TextStyle(color: tcRed, fontSize: 12),
                          ),
                        ),
                      if (conversation.isNotEmpty)
                        _AgentDetailSection(
                          title: 'Assistant messages',
                          child: _AgentConversationTrace(
                            lines: conversation,
                            compact: false,
                          ),
                        ),
                      if (conversation.isEmpty &&
                          _agentIssueText(agent).isEmpty)
                        Text(
                          'No assistant messages have been reported for this agent yet.',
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

class _AgentDetailSection extends StatelessWidget {
  const _AgentDetailSection({required this.title, required this.child});

  final String title;
  final Widget child;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.only(bottom: 16),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(
            title,
            style: TextStyle(
              color: context.tcPalette.muted,
              fontSize: 11,
              fontWeight: FontWeight.w800,
              letterSpacing: 0.3,
            ),
          ),
          const SizedBox(height: 7),
          child,
        ],
      ),
    );
  }
}

class _AgentActivityTrace extends StatelessWidget {
  const _AgentActivityTrace({required this.agent});

  final RuntimeWorkforceAgent agent;

  @override
  Widget build(BuildContext context) {
    final statusRows = _agentStatusTraceRows(agent);
    final assistantMessages = _assistantWorkforceMessages(agent);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        if (statusRows.isNotEmpty) _AgentStatusTrace(agent: agent),
        if (statusRows.isNotEmpty && assistantMessages.isNotEmpty)
          const SizedBox(height: 5),
        if (assistantMessages.isNotEmpty)
          _AgentConversationTrace(lines: assistantMessages),
      ],
    );
  }
}

class _AgentStatusTrace extends StatelessWidget {
  const _AgentStatusTrace({required this.agent});

  final RuntimeWorkforceAgent agent;

  @override
  Widget build(BuildContext context) {
    final rows = _agentStatusTraceRows(agent);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        for (final row in rows)
          Padding(
            padding: const EdgeInsets.only(bottom: 3),
            child: Row(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                SizedBox(
                  width: 64,
                  child: Text(
                    row.key,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: TextStyle(
                      color: row.key == 'issue' ? tcRed : tcBlue,
                      fontSize: 10,
                    ),
                  ),
                ),
                const SizedBox(width: 6),
                Expanded(
                  child: SelectableText(
                    row.value.replaceAll(RegExp(r'\s+'), ' '),
                    style: TextStyle(
                      color: row.key == 'issue' ? tcRed : tcTerminalText,
                      fontSize: 10,
                      height: 1.25,
                    ),
                  ),
                ),
              ],
            ),
          ),
      ],
    );
  }
}

class _AgentConversationTrace extends StatelessWidget {
  const _AgentConversationTrace({required this.lines, this.compact = true});

  final List<RuntimeWorkforceConversationLine> lines;
  final bool compact;

  @override
  Widget build(BuildContext context) {
    final hidden = compact ? math.max(0, lines.length - 8) : 0;
    final visible =
        compact ? lines.skip(hidden).toList(growable: false) : lines;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        for (final line in visible)
          Padding(
            padding: const EdgeInsets.only(bottom: 3),
            child: Row(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                SizedBox(
                  width: 42,
                  child: Text(
                    compactWorkforceRole(line.role),
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: TextStyle(
                      color: _workforceConversationRoleColor(line.role),
                      fontSize: 10,
                    ),
                  ),
                ),
                const SizedBox(width: 6),
                Expanded(
                  child: SelectableText(
                    compact
                        ? line.text.trim().replaceAll(RegExp(r'\s+'), ' ')
                        : line.text.trim(),
                    style: TextStyle(
                      color: _workforceConversationTextColor(line.role),
                      fontSize: 10,
                      height: 1.25,
                    ),
                  ),
                ),
              ],
            ),
          ),
        if (hidden > 0)
          Text(
            '$hidden older messages hidden',
            style: TextStyle(
              color: context.tcPalette.muted,
              fontSize: 10,
              fontStyle: FontStyle.italic,
            ),
          ),
      ],
    );
  }
}

Color _workforceConversationRoleColor(String role) {
  switch (compactWorkforceRole(role)) {
    case 'err':
      return tcRed;
    case 'tool':
      return tcYellow;
    default:
      return tcBlue;
  }
}

Color _workforceConversationTextColor(String role) {
  switch (compactWorkforceRole(role)) {
    case 'err':
      return tcRed;
    default:
      return tcTerminalText;
  }
}

List<_FriendlyWorkforceAgentDisplay> _friendlyActiveActivityRows(
  _FriendlyWorkforceSummary summary,
) {
  final rows = summary.agents.where((agent) {
    if (agent.issue.trim().isNotEmpty) {
      return true;
    }
    if (agent.activity.trim().isEmpty) {
      return false;
    }
    return agent.status == _FriendlyAgentStatus.working ||
        agent.status == _FriendlyAgentStatus.needsHelp ||
        agent.status == _FriendlyAgentStatus.waiting ||
        agent.status == _FriendlyAgentStatus.done;
  }).toList(growable: false);
  rows.sort((a, b) {
    int rank(_FriendlyWorkforceAgentDisplay agent) {
      switch (agent.status) {
        case _FriendlyAgentStatus.working:
          return 0;
        case _FriendlyAgentStatus.needsHelp:
          return 1;
        case _FriendlyAgentStatus.waiting:
          return 2;
        case _FriendlyAgentStatus.done:
          return 3;
        case _FriendlyAgentStatus.unknown:
          return 4;
      }
    }

    return rank(a).compareTo(rank(b));
  });
  return rows.take(3).toList(growable: false);
}

List<_WorkforceAgentLine> _workforceAgentLines(RuntimeWorkforce workforce) {
  return [
    for (final team in workforce.teams)
      for (final agent in team.agents)
        _WorkforceAgentLine(agent: agent, teamName: team.displayName),
    for (final agent in workforce.agents)
      _WorkforceAgentLine(agent: agent, teamName: ''),
  ];
}

String _workforceCoordinationProgressText(RuntimeWorkforce workforce) {
  for (final team in workforce.teams) {
    final orchestration = team.orchestration;
    if (orchestration.isEmpty) {
      continue;
    }
    final detail = firstNonEmpty([
      orchestration.resultSummary,
      orchestration.error,
      orchestration.activity,
      orchestration.verificationStatus,
      orchestration.status,
    ]).replaceAll(RegExp(r'\s+'), ' ').trim();
    if (detail.isEmpty) {
      continue;
    }
    final prefix = orchestration.isActive
        ? 'Coordinator running'
        : orchestration.isFailed
            ? 'Coordinator needs attention'
            : 'Coordinator finished';
    return '$prefix: ${previewText(detail, max: 180)}';
  }
  return '';
}

_FriendlyWorkforceSummary _friendlyWorkforceSummary(
    RuntimeWorkforce workforce) {
  var active = workforce.hasActiveAgents;
  final lines = _workforceAgentLines(workforce);
  final usedRoles = <String, int>{};
  final agents = <_FriendlyWorkforceAgentDisplay>[];

  for (final line in lines) {
    final baseRole = _friendlyWorkforceRole(line.agent.responsibility);
    final count = (usedRoles[baseRole] ?? 0) + 1;
    usedRoles[baseRole] = count;
    final role = count == 1 ? baseRole : '$baseRole $count';
    final issue = _agentIssueText(line.agent);
    final assistantMessage = _latestAssistantWorkforceMessage(line.agent);
    agents.add(
      _FriendlyWorkforceAgentDisplay(
        line: line,
        name: _friendlyAgentName(line.agent, fallbackRole: role),
        role: role,
        status: _friendlyAgentStatus(
          line.agent.status,
          hasIssue: issue.isNotEmpty,
          teamActive: active,
        ),
        activity: issue.isNotEmpty
            ? 'Hit a problem'
            : previewText(assistantMessage, max: 96),
        assistantMessage: assistantMessage,
        issue: issue,
        rawStatus: normalizeWorkforceStatus(line.agent.status),
      ),
    );
  }

  var working = agents
      .where((agent) => agent.status == _FriendlyAgentStatus.working)
      .length;
  var waiting = agents
      .where((agent) => agent.status == _FriendlyAgentStatus.waiting)
      .length;
  var done =
      agents.where((agent) => agent.status == _FriendlyAgentStatus.done).length;
  var needsHelp = agents
      .where((agent) => agent.status == _FriendlyAgentStatus.needsHelp)
      .length;
  var unknown = agents
      .where((agent) => agent.status == _FriendlyAgentStatus.unknown)
      .length;
  final total = math.max(workforce.totalAgents, agents.length);
  if (agents.isEmpty) {
    working = 0;
    waiting = 0;
    done = 0;
    needsHelp = 0;
    unknown = 0;
    for (final team in workforce.teams) {
      working += team.summary.running;
      done += team.summary.completed;
      needsHelp += team.summary.failed;
      unknown += team.summary.unknown;
    }
    for (final agent in workforce.agents) {
      switch (_friendlyAgentStatus(
        agent.status,
        hasIssue: _agentIssueText(agent).isNotEmpty,
        teamActive: active,
      )) {
        case _FriendlyAgentStatus.working:
          working++;
        case _FriendlyAgentStatus.waiting:
          waiting++;
        case _FriendlyAgentStatus.done:
          done++;
        case _FriendlyAgentStatus.needsHelp:
          needsHelp++;
        case _FriendlyAgentStatus.unknown:
          unknown++;
      }
    }
    if (active && working == 0 && total > 0) {
      working = 1;
      unknown = math.max(0, unknown - 1);
    }
  }
  final countsTerminal = total > 0 &&
      needsHelp == 0 &&
      working == 0 &&
      waiting == 0 &&
      unknown == 0 &&
      done >= total;
  if (countsTerminal) {
    active = false;
  }
  final headline = needsHelp > 0
      ? 'Team needs attention'
      : total > 0 && done >= total && working == 0 && waiting == 0 && !active
          ? 'Team finished'
          : working > 0 || active
              ? 'Team is working'
              : waiting > 0
                  ? 'Team is getting ready'
                  : done > 0 && done >= total
                      ? 'Team finished'
                      : 'Team is getting ready';

  return _FriendlyWorkforceSummary(
    headline: headline,
    countText: _friendlyWorkforceCountText(
      total: total,
      working: working,
      waiting: waiting,
      done: done,
      needsHelp: needsHelp,
      unknown: unknown,
      hasAgentDetails: agents.isNotEmpty,
    ),
    agents: agents,
    working: working,
    waiting: waiting,
    done: done,
    needsHelp: needsHelp,
    unknown: unknown,
    total: total,
  );
}

String _friendlyWorkforceRole(String responsibility) {
  final normalized = responsibility.trim().toLowerCase().replaceAll('-', '_');
  if (normalized.isEmpty) {
    return 'Agent';
  }
  if (_containsAny(normalized, const [
    'implement',
    'implementation',
    'build',
    'code',
    'frontend',
    'backend'
  ])) {
    return 'Builder';
  }
  if (_containsAny(normalized, const ['qa', 'test', 'verify', 'validation'])) {
    return 'Tester';
  }
  if (_containsAny(
      normalized, const ['review', 'pr_review', 'security_review'])) {
    return 'Reviewer';
  }
  if (_containsAny(normalized, const ['research', 'analysis', 'discovery'])) {
    return 'Researcher';
  }
  if (_containsAny(normalized, const ['plan', 'architecture', 'design'])) {
    return 'Planner';
  }
  if (_containsAny(normalized, const ['docs', 'documentation'])) {
    return 'Writer';
  }
  if (_containsAny(normalized, const ['debug', 'fix'])) {
    return 'Debugger';
  }
  return 'Agent';
}

String _friendlyAgentName(
  RuntimeWorkforceAgent agent, {
  required String fallbackRole,
}) {
  final explicit = _friendlyAgentRawName(agent.name);
  if (explicit.isNotEmpty) {
    return explicit;
  }
  final responsibility = _friendlyAgentRawName(agent.responsibility);
  if (responsibility.isNotEmpty) {
    final role = _friendlyWorkforceRole(agent.responsibility);
    return role == 'Agent' ? responsibility : role;
  }
  final idName = _friendlyAgentRawName(agent.agentId);
  if (idName.isNotEmpty && idName.toLowerCase() != 'agent') {
    return idName;
  }
  return fallbackRole.trim().isEmpty ? 'Agent' : fallbackRole.trim();
}

String _friendlyAgentRawName(String raw) {
  var value = raw.trim();
  if (value.isEmpty) {
    return '';
  }
  value = value.split(RegExp(r'[/\\]')).last;
  if (RegExp(
    r'^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$',
    caseSensitive: false,
  ).hasMatch(value)) {
    return '';
  }
  value = value
      .replaceAll(RegExp(r'^(team[_-]?)?agent[_-]?', caseSensitive: false), '')
      .replaceAll(RegExp(r'[_-]+'), ' ')
      .replaceAll(RegExp(r'\s+'), ' ')
      .trim();
  if (value.isEmpty) {
    return '';
  }
  return value.split(' ').where((part) => part.isNotEmpty).map((part) {
    if (part.length <= 2 && RegExp(r'^\d+$').hasMatch(part)) {
      return part;
    }
    return part.substring(0, 1).toUpperCase() + part.substring(1).toLowerCase();
  }).join(' ');
}

bool _containsAny(String value, List<String> needles) {
  return needles.any(value.contains);
}

_FriendlyAgentStatus _friendlyAgentStatus(
  String status, {
  required bool hasIssue,
  required bool teamActive,
}) {
  if (hasIssue) {
    return _FriendlyAgentStatus.needsHelp;
  }
  switch (normalizeWorkforceStatus(status)) {
    case 'running':
    case 'working':
    case 'in_progress':
    case 'active':
      return _FriendlyAgentStatus.working;
    case 'queued':
    case 'pending':
    case 'waiting':
    case 'created':
    case 'recovering':
      return _FriendlyAgentStatus.waiting;
    case 'completed':
    case 'complete':
    case 'done':
      return _FriendlyAgentStatus.done;
    case 'failed':
    case 'error':
      return _FriendlyAgentStatus.needsHelp;
    case '':
      return teamActive
          ? _FriendlyAgentStatus.waiting
          : _FriendlyAgentStatus.unknown;
    default:
      return teamActive
          ? _FriendlyAgentStatus.waiting
          : _FriendlyAgentStatus.unknown;
  }
}

String _friendlyAgentPanelStatusLabel(_FriendlyWorkforceAgentDisplay agent) {
  if (agent.issue.trim().isNotEmpty ||
      agent.status == _FriendlyAgentStatus.needsHelp) {
    return 'Error';
  }
  final activityLabel = _friendlyAgentActivityStatusLabel(agent);
  switch (normalizeWorkforceStatus(agent.rawStatus)) {
    case 'created':
    case 'queued':
    case 'pending':
      return 'Starting';
    case 'waiting':
    case 'recovering':
      return 'Waiting';
    case 'running':
    case 'working':
    case 'in_progress':
    case 'active':
      if (activityLabel.isNotEmpty) {
        return activityLabel;
      }
      return agent.assistantMessage.trim().isNotEmpty
          ? 'Answering'
          : 'Thinking';
    case 'completed':
    case 'complete':
    case 'done':
    case 'success':
      return 'Done';
    case 'failed':
    case 'error':
      return 'Error';
    case '':
      return agent.status == _FriendlyAgentStatus.waiting
          ? 'Starting'
          : 'Unknown';
    default:
      switch (agent.status) {
        case _FriendlyAgentStatus.working:
          if (activityLabel.isNotEmpty) {
            return activityLabel;
          }
          return agent.assistantMessage.trim().isNotEmpty
              ? 'Answering'
              : 'Thinking';
        case _FriendlyAgentStatus.waiting:
          return 'Waiting';
        case _FriendlyAgentStatus.done:
          return 'Done';
        case _FriendlyAgentStatus.needsHelp:
          return 'Error';
        case _FriendlyAgentStatus.unknown:
          return 'Unknown';
      }
  }
}

String _friendlyAgentActivityStatusLabel(_FriendlyWorkforceAgentDisplay agent) {
  final activity = _friendlyAgentCurrentActivity(agent).toLowerCase();
  if (activity.isEmpty) {
    return '';
  }
  if (_containsAny(activity, const [
    'tool:',
    'tool call',
    'tool_call',
    'using tool',
    'using bash',
    'using read_file',
    'using grep',
    'using glob',
    'using edit',
    'using write',
  ])) {
    return 'Tool call';
  }
  if (_containsAny(activity, const ['review', 'reviewing'])) {
    return 'Reviewing';
  }
  if (_containsAny(activity, const [
    'edit',
    'editing',
    'patch',
    'applying',
    'modify',
    'modifying',
    'refactor',
    'updating',
  ])) {
    return 'Editing';
  }
  if (_containsAny(activity, const [
    'write',
    'writing',
    'draft',
    'composing',
    'generating',
  ])) {
    return 'Writing';
  }
  if (_containsAny(activity, const ['plan', 'planning'])) {
    return 'Planning';
  }
  if (_containsAny(activity, const ['search', 'grep', 'glob', 'find'])) {
    return 'Searching';
  }
  if (_containsAny(activity, const ['read', 'scan', 'inspect', 'explore'])) {
    return 'Reading';
  }
  if (_containsAny(activity, const ['test', 'verify', 'checking', 'check'])) {
    return 'Checking';
  }
  if (_containsAny(activity, const ['run', 'running', 'build'])) {
    return 'Running';
  }
  return '';
}

String _friendlyAgentCurrentActivity(_FriendlyWorkforceAgentDisplay agent) {
  if (agent.issue.trim().isNotEmpty) {
    return agent.issue.trim();
  }
  final current = agent.agent.displayActivity.trim();
  if (current.isNotEmpty) {
    return current;
  }
  if (agent.assistantMessage.trim().isNotEmpty) {
    return 'answering';
  }
  return agent.activity.trim();
}

String _friendlyAgentPanelStatusDetail(_FriendlyWorkforceAgentDisplay agent) {
  final label = _friendlyAgentPanelStatusLabel(agent);
  final activity = _friendlyAgentCurrentActivity(agent);
  switch (label) {
    case 'Starting':
      return 'Starting up';
    case 'Thinking':
      return 'Thinking through the task';
    case 'Answering':
      return 'Answering now';
    case 'Tool call':
    case 'Editing':
    case 'Writing':
    case 'Reviewing':
    case 'Planning':
    case 'Searching':
    case 'Reading':
    case 'Checking':
    case 'Running':
      return activity.isEmpty ? label : previewText(activity, max: 96);
    case 'Waiting':
      return 'Waiting for its turn';
    case 'Done':
      return 'Done';
    case 'Error':
      return 'Needs attention';
    default:
      return 'Status unknown';
  }
}

String _friendlyWorkforceCountText({
  required int total,
  required int working,
  required int waiting,
  required int done,
  required int needsHelp,
  required int unknown,
  required bool hasAgentDetails,
}) {
  final parts = <String>['$total agent${total == 1 ? '' : 's'}'];
  if (needsHelp > 0) {
    parts.add('$needsHelp needs help');
  }
  if (working > 0) {
    parts.add('$working working');
  }
  if (waiting > 0) {
    parts.add('$waiting waiting');
  }
  if (done > 0 &&
      done == total &&
      needsHelp == 0 &&
      working == 0 &&
      waiting == 0 &&
      unknown == 0) {
    parts.add('all done');
  } else if (done > 0) {
    parts.add('$done done');
  }
  if (unknown > 0) {
    parts.add('$unknown unknown');
  }
  if (!hasAgentDetails && total > 0) {
    parts.add('status details loading');
  }
  return parts.join(' · ');
}

String _agentDetailText(_WorkforceAgentLine line) {
  final agent = line.agent;
  return [
    if (line.teamName.trim().isNotEmpty) line.teamName,
    agent.responsibility,
    if (agent.derivedState.trim().isNotEmpty &&
        normalizeWorkforceStatus(agent.derivedState) !=
            normalizeWorkforceStatus(agent.status))
      agent.derivedState,
    agent.model,
    agent.provider,
  ].where((value) => value.trim().isNotEmpty).join(' · ');
}

String _agentIssueText(RuntimeWorkforceAgent agent) {
  if (agent.error.trim().isNotEmpty) {
    return agent.error.trim();
  }
  if (agent.blocker.trim().isNotEmpty) {
    return agent.blocker.trim();
  }
  return '';
}

bool _agentHasInlineTrace(RuntimeWorkforceAgent agent) {
  return _assistantWorkforceMessages(agent).isNotEmpty ||
      _agentStatusTraceRows(agent).isNotEmpty;
}

List<MapEntry<String, String>> _agentStatusTraceRows(
  RuntimeWorkforceAgent agent,
) {
  final issue = _agentIssueText(agent);
  final route = [agent.provider, agent.model]
      .where((value) => value.trim().isNotEmpty)
      .join(' · ');
  final rows = <MapEntry<String, String>>[
    MapEntry('status', normalizeWorkforceStatus(agent.status)),
    if (agent.activity.trim().isNotEmpty)
      MapEntry('activity', agent.activity.trim()),
    if (issue.isNotEmpty) MapEntry('issue', issue),
    if (agent.derivedState.trim().isNotEmpty &&
        normalizeWorkforceStatus(agent.derivedState) !=
            normalizeWorkforceStatus(agent.status))
      MapEntry('derived', agent.derivedState.trim()),
    if (route.isNotEmpty) MapEntry('route', route),
    if (agent.outputFile.trim().isNotEmpty)
      MapEntry('result file', agent.outputFile.trim()),
    if (agent.manifestFile.trim().isNotEmpty)
      MapEntry('manifest', agent.manifestFile.trim()),
  ];
  return rows
      .where((row) => row.value.trim().isNotEmpty)
      .toList(growable: false);
}

class _WorkforceCounts {
  const _WorkforceCounts({
    required this.total,
    required this.running,
    required this.done,
    required this.failed,
  });

  final int total;
  final int running;
  final int done;
  final int failed;

  factory _WorkforceCounts.fromWorkforce(RuntimeWorkforce workforce) {
    final agents = _workforceAgentLines(workforce);
    var running = 0;
    var done = 0;
    var failed = 0;
    for (final line in agents) {
      final status = normalizeWorkforceStatus(line.agent.status);
      if (_agentIssueText(line.agent).isNotEmpty) {
        failed++;
      } else if (isActiveWorkforceStatus(status)) {
        running++;
      } else if (status == 'failed' || status == 'error') {
        failed++;
      } else if (status == 'completed' ||
          status == 'complete' ||
          status == 'done') {
        done++;
      }
    }
    if (agents.isEmpty) {
      for (final team in workforce.teams) {
        running += team.summary.running;
        done += team.summary.completed;
        failed += team.summary.failed;
      }
    }
    return _WorkforceCounts(
      total: math.max(workforce.totalAgents, agents.length),
      running: running,
      done: done,
      failed: failed,
    );
  }
}

class _WorkforceStatusPill extends StatelessWidget {
  const _WorkforceStatusPill({required this.status});

  final String status;

  @override
  Widget build(BuildContext context) {
    final normalized = normalizeWorkforceStatus(status);
    final color = workforceStatusColor(normalized);
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 7, vertical: 3),
      decoration: BoxDecoration(
        color: Colors.transparent,
        borderRadius: BorderRadius.circular(999),
        border: Border.all(color: color.withValues(alpha: 0.35)),
      ),
      child: Text(
        normalized.isEmpty ? 'unknown' : normalized,
        maxLines: 1,
        overflow: TextOverflow.ellipsis,
        style: TextStyle(color: color, fontSize: 10),
      ),
    );
  }
}

class _AgentStatusDot extends StatelessWidget {
  const _AgentStatusDot({required this.status});

  final String status;

  @override
  Widget build(BuildContext context) {
    return isActiveWorkforceStatus(status)
        ? const _WorkingPulse(size: 12, color: tcBlue)
        : Container(
            width: 8,
            height: 8,
            decoration: BoxDecoration(
              color: workforceStatusColor(status),
              shape: BoxShape.circle,
            ),
          );
  }
}

Color workforceStatusColor(String status) {
  switch (normalizeWorkforceStatus(status)) {
    case 'completed':
    case 'complete':
    case 'done':
      return tcGreen;
    case 'failed':
    case 'error':
      return tcRed;
    case 'running':
    case 'working':
    case 'in_progress':
    case 'active':
      return tcBlue;
    case 'queued':
    case 'pending':
    case 'waiting':
    case 'recovering':
    case 'created':
      return tcYellow;
    default:
      return tcMuted;
  }
}

String compactWorkforceRole(String role) {
  switch (role.trim().toLowerCase()) {
    case 'assistant':
      return 'asst';
    case 'user':
    case 'tool':
    case 'system':
      return role.trim().toLowerCase();
    case 'error':
      return 'err';
    case '':
      return 'msg';
    default:
      return previewText(role.trim().toLowerCase(), max: 6);
  }
}

class _WorkforceMonitorHeader extends StatelessWidget {
  const _WorkforceMonitorHeader({required this.workforce});

  final RuntimeWorkforce? workforce;

  @override
  Widget build(BuildContext context) {
    final active = workforce?.hasActiveAgents ?? false;
    final total = workforce?.totalAgents ?? 0;
    final failed = workforce?.failedAgents ?? 0;
    final status = workforce == null || workforce!.isEmpty
        ? 'no active team'
        : active
            ? 'live'
            : failed > 0
                ? 'needs review'
                : 'complete';
    final color = workforce == null || workforce!.isEmpty
        ? context.tcPalette.muted
        : failed > 0
            ? tcRed
            : active
                ? tcBlue
                : tcGreen;
    return Row(
      children: [
        Icon(Icons.smart_toy_outlined, size: 14, color: color),
        const SizedBox(width: 6),
        Expanded(
          child: Text(
            'Workforce monitor',
            maxLines: 1,
            overflow: TextOverflow.ellipsis,
            style: TextStyle(
              color: context.tcPalette.text,
              fontWeight: tcAppFontWeight,
              fontSize: tcRightPanelBaseFontSize,
            ),
          ),
        ),
        const SizedBox(width: 6),
        Flexible(
          child: Text(
            total == 0 ? status : '$total agents • $status',
            maxLines: 1,
            overflow: TextOverflow.ellipsis,
            textAlign: TextAlign.end,
            style: TextStyle(
              color: color,
              fontSize: tcRightPanelSmallFontSize,
              fontWeight: total == 0 ? FontWeight.w500 : FontWeight.w700,
            ),
          ),
        ),
      ],
    );
  }
}

String _activeWorkforceTeamId(RuntimeWorkforce workforce) {
  final activeTeams = workforce.teams
      .where((team) => isActiveWorkforceStatus(team.status))
      .toList(growable: false);
  final teams = activeTeams.isNotEmpty ? activeTeams : workforce.teams;
  for (final team in teams) {
    final id = team.teamId.trim();
    if (id.isNotEmpty) {
      return id;
    }
  }
  return '';
}

class _WorkforceMonitorView extends StatelessWidget {
  const _WorkforceMonitorView({
    required this.workforce,
    required this.onStopTeam,
  });

  final RuntimeWorkforce? workforce;
  final ValueChanged<String> onStopTeam;

  @override
  Widget build(BuildContext context) {
    final current = workforce;
    if (current == null || current.isEmpty) {
      return Center(
        child: Padding(
          padding: const EdgeInsets.all(24),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              Icon(
                Icons.smart_toy_outlined,
                size: 34,
                color: context.tcPalette.muted,
              ),
              const SizedBox(height: 10),
              Text(
                'No team agents are active for this chat.',
                textAlign: TextAlign.center,
                style: TextStyle(
                  color: context.tcPalette.text,
                  fontWeight: FontWeight.w700,
                  fontSize: tcRightPanelBaseFontSize,
                ),
              ),
              const SizedBox(height: 6),
              Text(
                'When an agent team starts, this tab shows live child-agent activity independently from the conversation stream.',
                textAlign: TextAlign.center,
                style: TextStyle(
                  color: context.tcPalette.muted,
                  height: 1.35,
                  fontSize: tcRightPanelSmallFontSize,
                ),
              ),
            ],
          ),
        ),
      );
    }

    final summary = _friendlyWorkforceSummary(current);
    return ListView(
      key: const ValueKey('right-panel-workforce-monitor'),
      padding: const EdgeInsets.all(10),
      children: [
        _FriendlyWorkforceSummaryCard(
          workforce: current,
          onStopTeam: onStopTeam,
          showActivityRows: false,
          showAgentChips: false,
        ),
        const SizedBox(height: 8),
        _WorkforceMonitorStats(summary: summary),
        const SizedBox(height: 8),
        for (final agent in summary.agents) ...[
          _WorkforceAgentCompactCard(agent: agent),
          const SizedBox(height: 7),
        ],
      ],
    );
  }
}

class _WorkforceMonitorStats extends StatelessWidget {
  const _WorkforceMonitorStats({required this.summary});

  final _FriendlyWorkforceSummary summary;

  @override
  Widget build(BuildContext context) {
    return Container(
      padding: const EdgeInsets.all(10),
      decoration: BoxDecoration(
        color: context.tcPalette.surface.withValues(alpha: 0.54),
        borderRadius: BorderRadius.circular(12),
        border: Border.all(
          color: context.tcPalette.line.withValues(alpha: 0.45),
          width: 0.7,
        ),
      ),
      child: Wrap(
        spacing: 8,
        runSpacing: 8,
        children: [
          _WorkforceMonitorStatChip(
            label: 'Working',
            value: summary.working,
            color: tcBlue,
          ),
          _WorkforceMonitorStatChip(
            label: 'Waiting',
            value: summary.waiting,
            color: tcYellow,
          ),
          _WorkforceMonitorStatChip(
            label: 'Done',
            value: summary.done,
            color: tcGreen,
          ),
          _WorkforceMonitorStatChip(
            label: 'Needs help',
            value: summary.needsHelp,
            color: tcRed,
          ),
        ],
      ),
    );
  }
}

class _WorkforceMonitorStatChip extends StatelessWidget {
  const _WorkforceMonitorStatChip({
    required this.label,
    required this.value,
    required this.color,
  });

  final String label;
  final int value;
  final Color color;

  @override
  Widget build(BuildContext context) {
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 5),
      decoration: BoxDecoration(
        color: color.withValues(alpha: 0.06),
        borderRadius: BorderRadius.circular(999),
        border: Border.all(color: color.withValues(alpha: 0.16), width: 0.7),
      ),
      child: Text(
        '$label $value',
        style: TextStyle(
          color: value == 0 ? context.tcPalette.muted : color,
          fontSize: tcRightPanelSmallFontSize,
          fontWeight: FontWeight.w700,
        ),
      ),
    );
  }
}
