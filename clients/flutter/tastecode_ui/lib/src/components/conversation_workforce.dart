// Extracted from conversation.dart to keep conversation UI maintainable.
part of '../tastecode_ui.dart';

class _WorkforceProgressBlock extends StatefulWidget {
  const _WorkforceProgressBlock({required this.workforce});

  final RuntimeWorkforce workforce;

  @override
  State<_WorkforceProgressBlock> createState() =>
      _WorkforceProgressBlockState();
}

class _WorkforceProgressBlockState extends State<_WorkforceProgressBlock> {
  bool _expanded = false;

  @override
  Widget build(BuildContext context) {
    final agents = _workforceAgentLines(widget.workforce);
    final counts = _WorkforceCounts.fromWorkforce(widget.workforce);
    final runningAgents = agents
        .where((agent) => isActiveWorkforceStatus(agent.agent.status))
        .toList(growable: false);
    final failed = counts.failed > 0;
    final running =
        runningAgents.isNotEmpty || widget.workforce.hasActiveAgents;
    final titleColor = failed
        ? tcRed
        : running
            ? tcToolRunningText
            : tcToolDoneText;
    final statusColor = failed
        ? tcRed
        : running
            ? tcToolRunningText
            : tcGreen;
    final headline = runningAgents.isNotEmpty
        ? '${runningAgents.first.agent.displayName} running'
        : failed
            ? '${counts.failed} failed'
            : '${counts.done}/${math.max(1, counts.total)} done';
    final meta = _workforceProgressMeta(widget.workforce, agents, counts);
    final hasDetails = agents.isNotEmpty || widget.workforce.teams.isNotEmpty;
    return AnimatedContainer(
      duration: const Duration(milliseconds: 180),
      curve: Curves.easeOutCubic,
      width: double.infinity,
      padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 6),
      decoration: const BoxDecoration(color: Colors.transparent),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          InkWell(
            onTap: hasDetails
                ? () {
                    setState(() {
                      _expanded = !_expanded;
                    });
                  }
                : null,
            borderRadius: BorderRadius.circular(6),
            child: Row(
              children: [
                Icon(
                  Icons.groups_2_outlined,
                  size: 16,
                  color: titleColor,
                ),
                const SizedBox(width: 8),
                Expanded(
                  child: running
                      ? _RunningToolRevealText(
                          headline,
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: TextStyle(
                            fontSize: responsiveToolCallFontSize(context),
                            fontWeight: tcAppFontWeight,
                            letterSpacing: 0,
                          ),
                        )
                      : Text(
                          headline,
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: TextStyle(
                            color: titleColor,
                            fontSize: responsiveToolCallFontSize(context),
                            fontWeight: tcAppFontWeight,
                          ),
                        ),
                ),
                if (meta.isNotEmpty) ...[
                  const SizedBox(width: 8),
                  Flexible(
                    child: Text(
                      meta,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: TextStyle(
                        color: tcMuted,
                        fontSize: responsiveToolCallFontSize(context),
                      ),
                    ),
                  ),
                ],
                if (hasDetails) ...[
                  const SizedBox(width: 4),
                  Icon(
                    _expanded
                        ? Icons.keyboard_arrow_up
                        : Icons.keyboard_arrow_down,
                    size: 16,
                    color: tcMuted,
                  ),
                ],
                const SizedBox(width: 8),
                _ToolStatusIndicator(
                  text: failed
                      ? 'failed'
                      : running
                          ? 'running'
                          : 'done',
                  success: !failed && !running,
                  color: statusColor,
                ),
              ],
            ),
          ),
          if (_expanded) ...[
            const SizedBox(height: 8),
            for (final team in widget.workforce.teams)
              _WorkforceTeamLine(team: team),
            for (final agent in agents)
              _WorkforceAgentLineView(
                key: ValueKey(
                    '${agent.teamName}:${agent.agent.agentId}:${agent.agent.conversation.length}'),
                line: agent,
              ),
          ],
        ],
      ),
    );
  }
}

class _WorkforceTeamLine extends StatelessWidget {
  const _WorkforceTeamLine({required this.team});

  final RuntimeWorkforceTeam team;

  @override
  Widget build(BuildContext context) {
    final total = math.max(1, team.totalAgents);
    final completed = team.summary.completed.clamp(0, total);
    return Padding(
      padding: const EdgeInsets.only(bottom: 4),
      child: Row(
        children: [
          const SizedBox(width: 24),
          const Icon(Icons.account_tree_outlined, size: 13, color: tcMuted),
          const SizedBox(width: 7),
          Expanded(
            child: Text(
              team.displayName,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: const TextStyle(color: tcMuted, fontSize: 11),
            ),
          ),
          _WorkforceStatusPill(status: team.status),
          const SizedBox(width: 8),
          Text(
            '$completed/$total done',
            style: const TextStyle(color: tcMuted, fontSize: 11),
          ),
        ],
      ),
    );
  }
}

class _WorkforceAgentLine {
  const _WorkforceAgentLine({
    required this.agent,
    required this.teamName,
  });

  final RuntimeWorkforceAgent agent;
  final String teamName;
}

class _WorkforceAgentLineView extends StatefulWidget {
  const _WorkforceAgentLineView({super.key, required this.line});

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
            onTap: hasConversation
                ? () {
                    setState(() {
                      _conversationExpanded = !_conversationExpanded;
                    });
                  }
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
                        color: tcMuted,
                        fontSize: responsiveToolCallFontSize(context),
                      ),
                    ),
                  ),
                ],
                if (hasConversation) ...[
                  const SizedBox(width: 4),
                  Icon(
                    _conversationExpanded
                        ? Icons.keyboard_arrow_up
                        : Icons.keyboard_arrow_down,
                    size: 15,
                    color: tcMuted,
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
                        style: const TextStyle(color: tcMuted, fontSize: 10),
                      ),
                    ),
                  if (detail.isNotEmpty && latest.isNotEmpty)
                    const Text(
                      ' · ',
                      style: TextStyle(color: tcMuted, fontSize: 10),
                    ),
                  if (latest.isNotEmpty)
                    Expanded(
                      child: Text(
                        latest,
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: const TextStyle(color: tcMuted, fontSize: 10),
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

class _AgentConversationTrace extends StatelessWidget {
  const _AgentConversationTrace({required this.lines});

  final List<RuntimeWorkforceConversationLine> lines;

  @override
  Widget build(BuildContext context) {
    final hidden = math.max(0, lines.length - 8);
    final visible = lines.skip(hidden).toList(growable: false);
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
                    line.text.trim().replaceAll(RegExp(r'\s+'), ' '),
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
            style: const TextStyle(
              color: tcMuted,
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

List<_WorkforceAgentLine> _workforceAgentLines(RuntimeWorkforce workforce) {
  return [
    for (final team in workforce.teams)
      for (final agent in team.agents)
        _WorkforceAgentLine(agent: agent, teamName: team.displayName),
    for (final agent in workforce.agents)
      _WorkforceAgentLine(agent: agent, teamName: ''),
  ];
}

String _workforceProgressMeta(
  RuntimeWorkforce workforce,
  List<_WorkforceAgentLine> agents,
  _WorkforceCounts counts,
) {
  final activeNames = agents
      .where((line) => isActiveWorkforceStatus(line.agent.status))
      .map((line) => line.agent.displayName)
      .where((name) => name.trim().isNotEmpty)
      .take(2)
      .join(', ');
  final behavior = workforceBehaviorSnapshot(workforce);
  final parts = <String>[
    '${counts.total} agents',
    if (counts.running > 0) '${counts.running} running',
    if (counts.failed > 0) '${counts.failed} failed',
    if (behavior.isNotEmpty) behavior,
    if (activeNames.isNotEmpty && behavior.isEmpty) activeNames,
  ];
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
        color: color.withValues(alpha: 0.12),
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
