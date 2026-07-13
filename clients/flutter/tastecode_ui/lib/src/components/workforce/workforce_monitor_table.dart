// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of '../../tastecode_ui.dart';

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
