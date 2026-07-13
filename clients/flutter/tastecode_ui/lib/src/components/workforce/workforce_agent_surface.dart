// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of '../../tastecode_ui.dart';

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
