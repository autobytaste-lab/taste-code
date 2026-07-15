// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Extracted from conversation.dart to keep conversation UI maintainable.
part of '../../tastecode_ui.dart';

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
  const _WorkforceMonitorHeader({
    required this.workforce,
    this.turnWorkSummaries = const [],
  });

  final RuntimeWorkforce? workforce;
  final List<ChatTurnWorkSummary> turnWorkSummaries;

  @override
  Widget build(BuildContext context) {
    final active = workforce?.hasActiveAgents ?? false;
    final total = workforce?.totalAgents ?? 0;
    final failed = workforce?.failedAgents ?? 0;
    final visibleTurnCount = turnWorkSummaries.length;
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
        if (visibleTurnCount > 0) ...[
          const SizedBox(width: 6),
          Text(
            visibleTurnCount == 1 ? '1 turn' : '$visibleTurnCount turns',
            maxLines: 1,
            overflow: TextOverflow.ellipsis,
            style: TextStyle(
              color: context.tcPalette.muted,
              fontSize: tcRightPanelSmallFontSize,
            ),
          ),
        ],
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
    this.turnWorkSummaries = const [],
  });

  final RuntimeWorkforce? workforce;
  final ValueChanged<String> onStopTeam;
  final List<ChatTurnWorkSummary> turnWorkSummaries;

  @override
  Widget build(BuildContext context) {
    final current = workforce;
    if ((current == null || current.isEmpty) && turnWorkSummaries.isEmpty) {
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

    final summary = current == null || current.isEmpty
        ? null
        : _friendlyWorkforceSummary(current);
    return ListView(
      key: const ValueKey('right-panel-workforce-monitor'),
      padding: const EdgeInsets.all(10),
      children: [
        if (turnWorkSummaries.isNotEmpty) ...[
          for (final summary in turnWorkSummaries)
            _TurnWorkSummaryCard(summary: summary),
          const SizedBox(height: 8),
        ],
        if (current != null && !current.isEmpty && summary != null) ...[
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
      ],
    );
  }
}

class _TurnWorkSummaryCard extends StatelessWidget {
  const _TurnWorkSummaryCard({required this.summary});

  final ChatTurnWorkSummary summary;

  @override
  Widget build(BuildContext context) {
    final counts = _WorkforceCounts.fromWorkforce(summary.workforce);
    final label = summary.active
        ? 'Current turn'
        : summary.completed
            ? 'Completed turn'
            : 'Turn in progress';
    return Container(
      margin: const EdgeInsets.only(bottom: 8),
      padding: const EdgeInsets.all(10),
      decoration: BoxDecoration(
        color: context.tcPalette.surface,
        borderRadius: BorderRadius.circular(12),
        border: Border.all(color: context.tcPalette.line),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              Icon(
                summary.active
                    ? Icons.play_circle_outline
                    : Icons.check_circle_outline,
                size: 14,
                color: summary.active ? tcBlue : tcGreen,
              ),
              const SizedBox(width: 6),
              Expanded(
                child: Text(
                  label,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(
                    color: context.tcPalette.text,
                    fontWeight: tcAppFontWeight,
                    fontSize: tcRightPanelBaseFontSize,
                  ),
                ),
              ),
              Text(
                'Worked for ${_formatTurnWorkDuration(summary.elapsed())}',
                style: TextStyle(
                  color: context.tcPalette.muted,
                  fontSize: tcRightPanelSmallFontSize,
                ),
              ),
            ],
          ),
          const SizedBox(height: 8),
          Wrap(
            spacing: 6,
            runSpacing: 6,
            children: [
              _WorkforceMonitorStatChip(
                label: 'Agents',
                value: counts.total,
                color: tcBlue,
              ),
              _WorkforceMonitorStatChip(
                label: 'Done',
                value: counts.done,
                color: tcGreen,
              ),
              _WorkforceMonitorStatChip(
                label: 'Running',
                value: counts.running,
                color: tcYellow,
              ),
              _WorkforceMonitorStatChip(
                label: 'Needs help',
                value: counts.failed,
                color: tcRed,
              ),
            ],
          ),
        ],
      ),
    );
  }
}

String _formatTurnWorkDuration(Duration duration) {
  final safe = duration.isNegative ? Duration.zero : duration;
  final minutes = safe.inMinutes;
  final seconds = safe.inSeconds.remainder(60);
  if (minutes <= 0) {
    return '${seconds}s';
  }
  return '${minutes}m ${seconds}s';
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
