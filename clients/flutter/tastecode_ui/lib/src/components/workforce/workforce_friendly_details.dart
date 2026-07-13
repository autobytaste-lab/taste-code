// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of '../../tastecode_ui.dart';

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
