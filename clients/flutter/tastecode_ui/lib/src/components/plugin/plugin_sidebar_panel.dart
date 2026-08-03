// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of '../../tastecode_ui.dart';

class PluginSidebarHeader extends StatelessWidget {
  const PluginSidebarHeader({super.key, required this.item});

  final PluginRightSidebarTabBinding item;

  @override
  Widget build(BuildContext context) {
    final status = _pluginStatusText(item.plugin);
    final statusColor = _pluginStatusColor(item.plugin);
    return SizedBox(
      height: 30,
      child: Row(
        children: [
          Icon(pluginSidebarIcon(item.tab.icon),
              size: 14, color: context.tcPalette.text),
          const SizedBox(width: 6),
          Expanded(
            flex: 3,
            child: Text(
              item.tab.title,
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
            flex: 2,
            child: Tooltip(
              message: '${item.plugin.name} · $status',
              child: Text(
                '${item.plugin.name} · $status',
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
                textAlign: TextAlign.end,
                style: TextStyle(
                  color: statusColor,
                  fontSize: tcRightPanelSmallFontSize,
                ),
              ),
            ),
          ),
        ],
      ),
    );
  }
}

class PluginWorkflowPanel extends StatefulWidget {
  const PluginWorkflowPanel({
    super.key,
    required this.item,
    required this.onRunAction,
  });

  final PluginRightSidebarTabBinding item;
  final Future<void> Function(
    PluginSummaryItem plugin,
    PluginRightSidebarTabItem tab,
    PluginRightSidebarActionItem action,
    String input,
  ) onRunAction;

  @override
  State<PluginWorkflowPanel> createState() => PluginWorkflowPanelState();
}

class PluginWorkflowPanelState extends State<PluginWorkflowPanel> {
  final _inputController = TextEditingController();
  var _busyActionId = '';
  var _selectedActionId = '';
  var _inputsOpen = true;
  var _statusOpen = true;
  var _advancedOpen = false;

  @override
  void dispose() {
    _inputController.dispose();
    super.dispose();
  }

  @override
  void didUpdateWidget(covariant PluginWorkflowPanel oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (oldWidget.item.key != widget.item.key) {
      _busyActionId = '';
      _selectedActionId = '';
      _inputController.clear();
      _inputsOpen = true;
      _statusOpen = true;
      _advancedOpen = false;
    }
  }

  Future<void> _run(PluginRightSidebarActionItem action) async {
    setState(() => _busyActionId = action.id);
    try {
      await widget.onRunAction(
        widget.item.plugin,
        widget.item.tab,
        action,
        _inputController.text,
      );
    } finally {
      if (mounted) {
        setState(() => _busyActionId = '');
      }
    }
  }

  Future<void> _runMcpConnectTest() async {
    final action = PluginRightSidebarActionItem(
      id: 'mcp-connect-test',
      label: 'Connect',
      description: 'Test this MCP client connection.',
      tool: '',
      action: 'connect',
      promptTemplate: mcpConnectTestPrompt(widget.item.plugin.id),
      execution: pluginActionExecutionDirect,
      primary: true,
    );
    setState(() => _busyActionId = action.id);
    try {
      await widget.onRunAction(
        widget.item.plugin,
        widget.item.tab,
        action,
        '',
      );
    } finally {
      if (mounted) {
        setState(() => _busyActionId = '');
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    final tab = widget.item.tab;
    final actions = _pluginPanelActions(tab);
    final selectedAction = actions.firstWhere(
      (action) => action.id == _selectedActionId,
      orElse: () => actions.first,
    );
    final toolName = tab.tool.isEmpty ? widget.item.plugin.name : tab.tool;
    return ListView(
      key: ValueKey('plugin-sidebar-body-${widget.item.key}'),
      padding: const EdgeInsets.fromLTRB(12, 10, 12, 14),
      children: [
        if (widget.item.plugin.mcpClient.isMcpConnectClient) ...[
          _PluginMcpClientConnectPanel(
            key: ValueKey('plugin-mcp-client-connect-${widget.item.key}'),
            plugin: widget.item.plugin,
            busy: _busyActionId == 'mcp-connect-test',
            onConnect: _runMcpConnectTest,
          ),
          const SizedBox(height: 10),
        ],
        _PluginCompactStatusCard(
          key: ValueKey('plugin-dashboard-status-${widget.item.key}'),
          item: widget.item,
          busyActionId: _busyActionId,
        ),
        const SizedBox(height: 10),
        _PluginPrimaryActionsRow(
          key: ValueKey('plugin-dashboard-primary-actions-${widget.item.key}'),
          actions: actions,
          busyActionId: _busyActionId,
          onRun: (action) => unawaited(_run(action)),
        ),
        const SizedBox(height: 10),
        if (actions.length > 1) ...[
          PluginActionSubTabs(
            actions: actions,
            selectedActionId: selectedAction.id,
            onSelected: (id) => setState(() => _selectedActionId = id),
          ),
          const SizedBox(height: 10),
        ],
        _PluginCompactSection(
          key: ValueKey('plugin-section-inputs-${widget.item.key}'),
          title: 'Inputs',
          summary: _inputController.text.trim().isEmpty
              ? tab.inputLabel
              : '${_inputController.text.trim().length} chars',
          open: _inputsOpen,
          onToggle: () => setState(() => _inputsOpen = !_inputsOpen),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Text(
                tab.inputLabel,
                style: TextStyle(color: context.tcPalette.muted, fontSize: 12),
              ),
              const SizedBox(height: 6),
              TextField(
                key: ValueKey('plugin-sidebar-input-${widget.item.key}'),
                controller: _inputController,
                minLines: 1,
                maxLines: 4,
                style: TextStyle(color: context.tcPalette.text, fontSize: 13),
                decoration: InputDecoration(
                  isDense: true,
                  hintText: tab.inputHint.trim().isEmpty ? null : tab.inputHint,
                  hintStyle: TextStyle(color: context.tcPalette.muted),
                  filled: true,
                  fillColor: context.tcPalette.sidebarBackground,
                  contentPadding:
                      const EdgeInsets.symmetric(horizontal: 10, vertical: 8),
                  border: OutlineInputBorder(
                    borderRadius: BorderRadius.circular(8),
                    borderSide: BorderSide(color: context.tcPalette.line),
                  ),
                  enabledBorder: OutlineInputBorder(
                    borderRadius: BorderRadius.circular(8),
                    borderSide: BorderSide(color: context.tcPalette.line),
                  ),
                  focusedBorder: OutlineInputBorder(
                    borderRadius: BorderRadius.circular(8),
                    borderSide: BorderSide(color: context.tcPalette.text),
                  ),
                ),
                onChanged: (_) => setState(() {}),
              ),
              if (selectedAction.description.trim().isNotEmpty) ...[
                const SizedBox(height: 8),
                Text(
                  selectedAction.description,
                  style: TextStyle(
                    color: context.tcPalette.muted,
                    fontSize: 12,
                    height: 1.3,
                  ),
                ),
              ],
            ],
          ),
        ),
        if (widget.item.plugin.mcp.hasServers) ...[
          const SizedBox(height: 8),
          _PluginMcpSummaryCard(
            key: ValueKey('plugin-mcp-summary-${widget.item.key}'),
            plugin: widget.item.plugin,
          ),
        ],
        const SizedBox(height: 8),
        _PluginCompactSection(
          key: ValueKey('plugin-section-status-${widget.item.key}'),
          title: 'Status',
          summary: widget.item.plugin.lastError.trim().isEmpty
              ? _pluginStatusText(widget.item.plugin)
              : 'See error',
          open: _statusOpen,
          onToggle: () => setState(() => _statusOpen = !_statusOpen),
          child: _PluginStatusDetails(item: widget.item),
        ),
        const SizedBox(height: 8),
        _PluginCompactSection(
          key: ValueKey('plugin-section-advanced-${widget.item.key}'),
          title: 'Advanced',
          summary: toolName,
          open: _advancedOpen,
          onToggle: () => setState(() => _advancedOpen = !_advancedOpen),
          child: Text(
            'Runs through ${widget.item.plugin.name} plugin tool `$toolName`.',
            style: TextStyle(
                color: context.tcPalette.muted, fontSize: 11, height: 1.3),
          ),
        ),
      ],
    );
  }
}

class _PluginMcpClientConnectPanel extends StatelessWidget {
  const _PluginMcpClientConnectPanel({
    super.key,
    required this.plugin,
    required this.busy,
    required this.onConnect,
  });

  final PluginSummaryItem plugin;
  final bool busy;
  final Future<void> Function() onConnect;

  @override
  Widget build(BuildContext context) {
    final client = plugin.mcpClient;
    return Container(
      padding: const EdgeInsets.all(10),
      decoration: BoxDecoration(
        color: context.tcPalette.surface,
        borderRadius: BorderRadius.circular(10),
        border: Border.all(color: context.tcPalette.line),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Row(
            children: [
              Icon(Icons.hub_outlined, size: 16, color: context.tcPalette.text),
              const SizedBox(width: 8),
              Expanded(
                child: Text(
                  client.status.isEmpty ? 'Not connected' : client.status,
                  style: TextStyle(
                    color: context.tcPalette.text,
                    fontWeight: tcAppFontWeight,
                    fontSize: 13,
                  ),
                ),
              ),
              if (client.canConnect)
                TextButton.icon(
                  onPressed: busy ? null : () => unawaited(onConnect()),
                  icon: busy
                      ? const SizedBox(
                          width: 12,
                          height: 12,
                          child: CircularProgressIndicator(strokeWidth: 2),
                        )
                      : const Icon(Icons.play_arrow_outlined, size: 16),
                  label: Text(busy ? 'Connecting…' : 'Connect'),
                ),
            ],
          ),
          const SizedBox(height: 8),
          _PluginMcpClientField(label: 'Source', value: client.sourceUrl),
          _PluginMcpClientField(label: 'Intent', value: client.intent),
          _PluginMcpClientField(label: 'Server key', value: client.serverKey),
          _PluginMcpClientField(
            label: 'Transport',
            value: client.transportSummary,
          ),
          _PluginMcpClientField(label: 'Auth', value: client.authStatus),
          _PluginMcpClientField(
            label: 'Tools/resources',
            value:
                '${client.discoveredToolCount}/${client.discoveredResourceCount}',
          ),
          if (client.lastTestResult.trim().isNotEmpty)
            _PluginMcpClientField(
              label: 'Last test',
              value: client.lastTestResult,
            ),
        ],
      ),
    );
  }
}

class _PluginMcpClientField extends StatelessWidget {
  const _PluginMcpClientField({required this.label, required this.value});

  final String label;
  final String value;

  @override
  Widget build(BuildContext context) {
    if (value.trim().isEmpty) {
      return const SizedBox.shrink();
    }
    return Padding(
      padding: const EdgeInsets.only(top: 4),
      child: Text(
        '$label: $value',
        maxLines: 3,
        overflow: TextOverflow.ellipsis,
        style: TextStyle(
            color: context.tcPalette.muted, fontSize: 12, height: 1.25),
      ),
    );
  }
}

class _PluginCompactStatusCard extends StatelessWidget {
  const _PluginCompactStatusCard({
    super.key,
    required this.item,
    required this.busyActionId,
  });

  final PluginRightSidebarTabBinding item;
  final String busyActionId;

  @override
  Widget build(BuildContext context) {
    final busy = busyActionId.isNotEmpty;
    final status = busy ? 'Running…' : _pluginStatusText(item.plugin);
    final color = busy ? tcYellow : _pluginStatusColor(item.plugin);
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 8),
      decoration: BoxDecoration(
        color: context.tcPalette.surface,
        borderRadius: BorderRadius.circular(10),
        border: Border.all(color: context.tcPalette.line),
      ),
      child: Row(
        children: [
          Icon(
            busy ? Icons.hourglass_top : _pluginStatusIcon(item.plugin),
            size: 15,
            color: color,
          ),
          const SizedBox(width: 8),
          Expanded(
            child: Text(
              status,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: TextStyle(
                color: color,
                fontSize: 12,
                fontWeight: tcAppFontWeight,
              ),
            ),
          ),
          const SizedBox(width: 8),
          Text(
            '${item.tab.actions.length} actions',
            style: TextStyle(color: context.tcPalette.muted, fontSize: 11),
          ),
        ],
      ),
    );
  }
}

class _PluginPrimaryActionsRow extends StatelessWidget {
  const _PluginPrimaryActionsRow({
    super.key,
    required this.actions,
    required this.busyActionId,
    required this.onRun,
  });

  final List<PluginRightSidebarActionItem> actions;
  final String busyActionId;
  final ValueChanged<PluginRightSidebarActionItem> onRun;

  @override
  Widget build(BuildContext context) {
    final visibleActions = actions.take(4).toList(growable: false);
    return Wrap(
      spacing: 8,
      runSpacing: 8,
      children: [
        for (final action in visibleActions)
          PluginActionButton(
            action: action,
            busy: busyActionId == action.id,
            disabled: busyActionId.isNotEmpty,
            onRun: () => onRun(action),
          ),
      ],
    );
  }
}

class _PluginMcpSummaryCard extends StatelessWidget {
  const _PluginMcpSummaryCard({super.key, required this.plugin});

  final PluginSummaryItem plugin;

  @override
  Widget build(BuildContext context) {
    final summary = plugin.mcp;
    final needsSecrets = summary.needsSecrets;
    final hasFailures = summary.failedCount > 0;
    final color = needsSecrets || hasFailures ? tcYellow : tcMuted;
    final text = needsSecrets
        ? '${summary.blockedCount} need secrets'
        : hasFailures
            ? '${summary.failedCount} failed'
            : '${summary.readyCount}/${summary.declaredCount} ready';
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 8),
      decoration: BoxDecoration(
        color: context.tcPalette.surface.withValues(alpha: 0.58),
        borderRadius: BorderRadius.circular(10),
        border: Border.all(color: context.tcPalette.line),
      ),
      child: Row(
        children: [
          Icon(
            needsSecrets ? Icons.key_outlined : Icons.hub_outlined,
            size: 15,
            color: color,
          ),
          const SizedBox(width: 8),
          Text(
            'MCP servers',
            style: TextStyle(
              color: context.tcPalette.text,
              fontSize: 12,
              fontWeight: tcAppFontWeight,
            ),
          ),
          const SizedBox(width: 8),
          Expanded(
            child: Text(
              text,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              textAlign: TextAlign.end,
              style: TextStyle(color: color, fontSize: 11),
            ),
          ),
        ],
      ),
    );
  }
}

class _PluginCompactSection extends StatelessWidget {
  const _PluginCompactSection({
    super.key,
    required this.title,
    required this.summary,
    required this.open,
    required this.onToggle,
    required this.child,
  });

  final String title;
  final String summary;
  final bool open;
  final VoidCallback onToggle;
  final Widget child;

  @override
  Widget build(BuildContext context) {
    return Container(
      decoration: BoxDecoration(
        color: context.tcPalette.surface.withValues(alpha: 0.58),
        borderRadius: BorderRadius.circular(10),
        border: Border.all(color: context.tcPalette.line),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          InkWell(
            borderRadius: BorderRadius.circular(10),
            onTap: onToggle,
            child: Padding(
              padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 8),
              child: Row(
                children: [
                  Icon(
                    open
                        ? Icons.keyboard_arrow_down
                        : Icons.keyboard_arrow_right,
                    size: 16,
                    color: context.tcPalette.muted,
                  ),
                  const SizedBox(width: 6),
                  Text(
                    title,
                    style: TextStyle(
                      color: context.tcPalette.text,
                      fontSize: 12,
                      fontWeight: tcAppFontWeight,
                    ),
                  ),
                  const SizedBox(width: 8),
                  Expanded(
                    child: Text(
                      summary,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      textAlign: TextAlign.end,
                      style: TextStyle(
                          color: context.tcPalette.muted, fontSize: 11),
                    ),
                  ),
                ],
              ),
            ),
          ),
          if (open)
            Padding(
              padding: const EdgeInsets.fromLTRB(10, 0, 10, 10),
              child: child,
            ),
        ],
      ),
    );
  }
}

class _PluginStatusDetails extends StatelessWidget {
  const _PluginStatusDetails({required this.item});

  final PluginRightSidebarTabBinding item;

  @override
  Widget build(BuildContext context) {
    final description = item.tab.description.trim();
    final error = item.plugin.lastError.trim();
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        if (description.isNotEmpty)
          Text(
            description,
            style: TextStyle(
                color: context.tcPalette.muted, fontSize: 12, height: 1.3),
          ),
        if (error.isNotEmpty) ...[
          if (description.isNotEmpty) const SizedBox(height: 8),
          Text(
            error,
            maxLines: 2,
            overflow: TextOverflow.ellipsis,
            style: const TextStyle(
              color: tcRed,
              fontSize: 12,
              fontWeight: tcAppFontWeight,
              height: 1.3,
            ),
          ),
        ],
      ],
    );
  }
}

class PluginActionSubTabs extends StatelessWidget {
  const PluginActionSubTabs({
    super.key,
    required this.actions,
    required this.selectedActionId,
    required this.onSelected,
  });

  final List<PluginRightSidebarActionItem> actions;
  final String selectedActionId;
  final ValueChanged<String> onSelected;

  @override
  Widget build(BuildContext context) {
    return SizedBox(
      height: 36,
      child: ListView.separated(
        scrollDirection: Axis.horizontal,
        itemCount: actions.length,
        separatorBuilder: (context, index) => const SizedBox(width: 8),
        itemBuilder: (context, index) {
          final action = actions[index];
          final selected = action.id == selectedActionId;
          return ChoiceChip(
            key: ValueKey('plugin-action-subtab-${action.id}'),
            selected: selected,
            showCheckmark: false,
            onSelected: (_) => onSelected(action.id),
            label: Text(action.label),
            labelStyle: TextStyle(
              color: selected ? tcText : tcMuted,
              fontSize: 12,
              fontWeight: tcAppFontWeight,
            ),
            visualDensity: VisualDensity.compact,
            selectedColor: const Color(0xff242426),
            backgroundColor: Colors.transparent,
            side: BorderSide.none,
            shape: const StadiumBorder(),
          );
        },
      ),
    );
  }
}

class PluginActionButton extends StatelessWidget {
  const PluginActionButton({
    super.key,
    required this.action,
    required this.busy,
    required this.disabled,
    required this.onRun,
  });

  final PluginRightSidebarActionItem action;
  final bool busy;
  final bool disabled;
  final VoidCallback onRun;

  @override
  Widget build(BuildContext context) {
    final icon = busy
        ? const SizedBox(
            width: 14,
            height: 14,
            child: CircularProgressIndicator(strokeWidth: 2),
          )
        : Icon(action.primary ? Icons.play_arrow : Icons.playlist_play,
            size: 15);
    final label = Text(
      action.label,
      maxLines: 1,
      overflow: TextOverflow.ellipsis,
    );
    if (action.primary) {
      return ElevatedButton.icon(
        onPressed: disabled ? null : onRun,
        icon: icon,
        label: label,
        style: ElevatedButton.styleFrom(
          visualDensity: VisualDensity.compact,
          padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 7),
          textStyle: const TextStyle(fontSize: 12, fontWeight: tcAppFontWeight),
        ),
      );
    }
    return OutlinedButton.icon(
      onPressed: disabled ? null : onRun,
      icon: icon,
      label: label,
      style: OutlinedButton.styleFrom(
        visualDensity: VisualDensity.compact,
        padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 7),
        textStyle: const TextStyle(fontSize: 12, fontWeight: tcAppFontWeight),
      ),
    );
  }
}

List<PluginRightSidebarActionItem> _pluginPanelActions(
  PluginRightSidebarTabItem tab,
) {
  if (tab.actions.isNotEmpty) {
    return tab.actions;
  }
  return const [
    PluginRightSidebarActionItem(
      id: 'status',
      label: 'Status',
      description: '',
      tool: '',
      action: 'status',
      promptTemplate: '',
      execution: pluginActionExecutionDirect,
      primary: true,
    ),
  ];
}

String _pluginStatusText(PluginSummaryItem plugin) {
  if (plugin.mcpClient.isMcpConnectClient) {
    final status = plugin.mcpClient.status.trim();
    return status.isEmpty ? 'Not connected' : status;
  }
  if (plugin.lastError.trim().isNotEmpty) {
    return 'Failed';
  }
  final state = plugin.state.trim();
  if (state.isEmpty) {
    return 'Ready';
  }
  return state[0].toUpperCase() + state.substring(1);
}

Color _pluginStatusColor(PluginSummaryItem plugin) {
  if (plugin.mcpClient.isMcpConnectClient) {
    switch (plugin.mcpClient.status.trim().toLowerCase()) {
      case 'connected':
        return tcGreen;
      case 'connecting':
      case 'needs auth':
      case 'missing credentials':
        return tcYellow;
      case 'failed':
        return tcRed;
      default:
        return tcMuted;
    }
  }
  if (plugin.lastError.trim().isNotEmpty) {
    return tcRed;
  }
  final state = plugin.state.trim().toLowerCase();
  if (state.contains('running') || state.contains('busy')) {
    return tcYellow;
  }
  if (state.contains('failed') || state.contains('error')) {
    return tcRed;
  }
  return tcMuted;
}

IconData _pluginStatusIcon(PluginSummaryItem plugin) {
  if (plugin.mcpClient.isMcpConnectClient) {
    switch (plugin.mcpClient.status.trim().toLowerCase()) {
      case 'connected':
        return Icons.check_circle_outline;
      case 'connecting':
        return Icons.hourglass_top;
      case 'failed':
        return Icons.error_outline;
      default:
        return Icons.hub_outlined;
    }
  }
  if (plugin.lastError.trim().isNotEmpty) {
    return Icons.error_outline;
  }
  final state = plugin.state.trim().toLowerCase();
  if (state.contains('running') || state.contains('busy')) {
    return Icons.hourglass_top;
  }
  if (state.contains('failed') || state.contains('error')) {
    return Icons.error_outline;
  }
  return Icons.check_circle_outline;
}
