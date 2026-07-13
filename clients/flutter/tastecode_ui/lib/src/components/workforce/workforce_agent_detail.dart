// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of '../../tastecode_ui.dart';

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
