part of '../../../main.dart';

enum _IosMobileRightPanelMode { approvals, review, runtime, settings }

extension _TasteCodeIosMobileRightPanel on _TasteCodeIosHomeState {
  Future<void> _openMobileRightPanel({_IosMobileRightPanelMode? mode}) async {
    final initialMode = mode ?? _mobileRightPanelMode;
    _setMobileRightPanelMode(initialMode);
    var sheetMode = initialMode;
    await showModalBottomSheet<void>(
      context: context,
      isScrollControlled: true,
      useSafeArea: true,
      backgroundColor: Colors.transparent,
      builder: (context) {
        return StatefulBuilder(
          builder: (context, setSheetState) {
            void selectMode(_IosMobileRightPanelMode nextMode) {
              setSheetState(() {
                sheetMode = nextMode;
              });
              _setMobileRightPanelMode(nextMode);
            }

            return _IosRightPanelSheet(
              mode: sheetMode,
              tabs: _mobileRightPanelTabs(sheetMode, selectMode),
              child: _mobileRightPanelBody(sheetMode),
            );
          },
        );
      },
    );
  }

  List<RightSidebarTabDescriptor<_IosMobileRightPanelMode>>
      _mobileRightPanelTabs(
    _IosMobileRightPanelMode selectedMode,
    ValueChanged<_IosMobileRightPanelMode> onSelected,
  ) {
    return [
      RightSidebarTabDescriptor(
        id: 'approvals',
        mode: _IosMobileRightPanelMode.approvals,
        label: 'Approvals',
        icon: Icons.task_alt,
        selected: selectedMode == _IosMobileRightPanelMode.approvals,
        closable: false,
        onTap: () => onSelected(_IosMobileRightPanelMode.approvals),
      ),
      RightSidebarTabDescriptor(
        id: 'review',
        mode: _IosMobileRightPanelMode.review,
        label: 'Review',
        icon: Icons.rate_review_outlined,
        selected: selectedMode == _IosMobileRightPanelMode.review,
        closable: false,
        onTap: () => onSelected(_IosMobileRightPanelMode.review),
      ),
      RightSidebarTabDescriptor(
        id: 'runtime',
        mode: _IosMobileRightPanelMode.runtime,
        label: 'Runtime',
        icon: Icons.dns_outlined,
        selected: selectedMode == _IosMobileRightPanelMode.runtime,
        closable: false,
        onTap: () => onSelected(_IosMobileRightPanelMode.runtime),
      ),
      RightSidebarTabDescriptor(
        id: 'settings',
        mode: _IosMobileRightPanelMode.settings,
        label: 'Settings',
        icon: Icons.tune,
        selected: selectedMode == _IosMobileRightPanelMode.settings,
        closable: false,
        onTap: () => onSelected(_IosMobileRightPanelMode.settings),
      ),
    ];
  }

  Widget _mobileRightPanelBody(_IosMobileRightPanelMode mode) {
    switch (mode) {
      case _IosMobileRightPanelMode.approvals:
        return _buildMobileApprovalsPanel();
      case _IosMobileRightPanelMode.review:
        return _buildMobileReviewPanel();
      case _IosMobileRightPanelMode.runtime:
        return _buildMobileRuntimePanel();
      case _IosMobileRightPanelMode.settings:
        return _buildMobileSettingsPanel();
    }
  }

  Widget _buildMobileApprovalsPanel() {
    final asks = _pendingRuntimeAsks();
    if (asks.isEmpty) {
      return const _IosRightPanelEmptyState(
        icon: Icons.task_alt,
        title: 'No pending approvals',
        body: 'Runtime questions and permission requests will appear here.',
      );
    }
    return Column(
      children: [
        for (final ask in asks) ...[
          _IosRightPanelTile(
            icon: Icons.touch_app_outlined,
            title: 'Approval needed',
            subtitle: ask.question,
            child: Wrap(
              spacing: 8,
              runSpacing: 8,
              children: [
                for (final option
                    in ask.options.isEmpty ? const ['Yes', 'No'] : ask.options)
                  FilledButton.tonal(
                    onPressed:
                        ask.answered ? null : () => _answerAsk(ask, option),
                    child: Text(option),
                  ),
              ],
            ),
          ),
          const SizedBox(height: 10),
        ],
      ],
    );
  }

  Widget _buildMobileReviewPanel() {
    final tools = _recentRuntimeTools();
    if (tools.isEmpty) {
      return const _IosRightPanelEmptyState(
        icon: Icons.rate_review_outlined,
        title: 'No review activity',
        body:
            'Tool calls, changed files, and review signals from the current chat appear here.',
      );
    }
    return Column(
      children: [
        for (final tool in tools.take(8)) ...[
          _IosRightPanelTile(
            icon: tool.isError
                ? Icons.error_outline
                : tool.running
                    ? Icons.sync
                    : Icons.build_circle_outlined,
            iconColor: tool.isError
                ? _red
                : tool.running
                    ? _yellow
                    : _green,
            title: tool.displayName,
            subtitle: tool.running
                ? 'Running'
                : tool.shortOutput.trim().isEmpty
                    ? 'Completed'
                    : tool.shortOutput,
          ),
          const SizedBox(height: 10),
        ],
      ],
    );
  }

  Widget _buildMobileRuntimePanel() {
    final session = _session;
    final workspace = _activeWorkspace;
    final provider = [
      if (session?.provider.trim().isNotEmpty == true) session!.provider,
      if (session?.model.trim().isNotEmpty == true) session!.model,
    ].join(' / ');
    final contextText = session == null || session.contextMax <= 0
        ? 'Unknown'
        : '${session.contextUsed} / ${session.contextMax}';
    return Column(
      children: [
        _IosRightPanelTile(
          icon: _refreshing ? Icons.sync : Icons.power_settings_new,
          iconColor: _status.toLowerCase().contains('offline') ? _red : _green,
          title: _status,
          subtitle: _api.baseUrl,
        ),
        const SizedBox(height: 10),
        _IosRightPanelMetricGrid(
          metrics: [
            _IosRightPanelMetric(
              label: 'Workspace',
              value: workspace?.name ?? projectNameFromPath(session?.cwd ?? ''),
            ),
            _IosRightPanelMetric(
              label: 'Provider',
              value: provider.trim().isEmpty ? 'Unknown' : provider,
            ),
            _IosRightPanelMetric(
              label: 'Permission',
              value: session?.permissionMode ?? 'Unknown',
            ),
            _IosRightPanelMetric(label: 'Context', value: contextText),
            _IosRightPanelMetric(
              label: 'Push',
              value: _pushStatus == null
                  ? 'Unknown'
                  : _pushStatus!.registered
                      ? 'Registered'
                      : 'Pending',
            ),
          ],
        ),
        const SizedBox(height: 12),
        SizedBox(
          width: double.infinity,
          child: FilledButton.icon(
            onPressed: _refreshing ? null : _refreshRuntime,
            icon: _refreshing
                ? const SizedBox(
                    width: 16,
                    height: 16,
                    child: CircularProgressIndicator(strokeWidth: 2),
                  )
                : const Icon(Icons.refresh),
            label: Text(_refreshing ? 'Refreshing' : 'Refresh runtime'),
          ),
        ),
      ],
    );
  }

  Widget _buildMobileSettingsPanel() {
    return Column(
      children: [
        _IosRightPanelAction(
          icon: Icons.refresh,
          title: 'Refresh runtime',
          subtitle: _api.baseUrl,
          onPressed: _refreshRuntime,
        ),
        const SizedBox(height: 10),
        _IosRightPanelAction(
          icon: Icons.notifications_active_outlined,
          title: _registeringPush ? 'Registering push' : 'Register push',
          subtitle: _pushStatus?.registered == true
              ? 'Device registered'
              : 'Enable mobile approvals',
          onPressed: _registeringPush ? null : _registerPush,
        ),
        const SizedBox(height: 10),
        _IosRightPanelAction(
          icon: Icons.link_off,
          title: 'Forget runtime',
          subtitle: 'Return to pairing',
          destructive: true,
          onPressed: () {
            Navigator.of(context).maybePop();
            unawaited(_forgetRuntime());
          },
        ),
      ],
    );
  }

  List<RuntimeAsk> _pendingRuntimeAsks() {
    return [
      for (final message in _messages)
        for (final ask in message.asks)
          if (!ask.answered) ask,
    ];
  }

  List<RuntimeTool> _recentRuntimeTools() {
    return [
      for (final message in _messages.reversed)
        for (final tool in message.tools.values.toList().reversed) tool,
    ];
  }
}

class _IosRightPanelSheet extends StatelessWidget {
  const _IosRightPanelSheet({
    required this.mode,
    required this.tabs,
    required this.child,
  });

  final _IosMobileRightPanelMode mode;
  final List<RightSidebarTabDescriptor<_IosMobileRightPanelMode>> tabs;
  final Widget child;

  @override
  Widget build(BuildContext context) {
    final height = MediaQuery.sizeOf(context).height * 0.86;
    return Align(
      alignment: Alignment.bottomCenter,
      child: ConstrainedBox(
        constraints: BoxConstraints(maxHeight: height),
        child: Container(
          decoration: const BoxDecoration(
            color: Color(0xff111318),
            borderRadius: BorderRadius.vertical(top: Radius.circular(28)),
            border: Border(top: BorderSide(color: Color(0xff2c3240))),
          ),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              const SizedBox(height: 10),
              Container(
                width: 42,
                height: 4,
                decoration: BoxDecoration(
                  color: const Color(0xff4a5161),
                  borderRadius: BorderRadius.circular(4),
                ),
              ),
              Padding(
                padding: const EdgeInsets.fromLTRB(20, 18, 12, 12),
                child: Row(
                  children: [
                    const Expanded(
                      child: Text(
                        'Right panel',
                        style: TextStyle(
                          color: _text,
                          fontSize: 20,
                          fontWeight: FontWeight.w600,
                        ),
                      ),
                    ),
                    IconButton(
                      tooltip: 'Close',
                      onPressed: () => Navigator.of(context).maybePop(),
                      icon: const Icon(Icons.close, color: _muted),
                    ),
                  ],
                ),
              ),
              _IosRightPanelTabBar(tabs: tabs),
              Flexible(
                child: SingleChildScrollView(
                  padding: const EdgeInsets.fromLTRB(20, 18, 20, 28),
                  child: child,
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }
}

class _IosRightPanelTabBar extends StatelessWidget {
  const _IosRightPanelTabBar({required this.tabs});

  final List<RightSidebarTabDescriptor<_IosMobileRightPanelMode>> tabs;

  @override
  Widget build(BuildContext context) {
    return SizedBox(
      height: 44,
      child: ListView.separated(
        padding: const EdgeInsets.symmetric(horizontal: 20),
        scrollDirection: Axis.horizontal,
        itemCount: tabs.length,
        separatorBuilder: (_, __) => const SizedBox(width: 8),
        itemBuilder: (context, index) {
          final tab = tabs[index];
          return ChoiceChip(
            selected: tab.selected,
            onSelected: (_) => tab.onTap?.call(),
            avatar: Icon(
              tab.icon,
              size: 18,
              color: tab.selected ? const Color(0xff181818) : _muted,
            ),
            label: Text(tab.label),
            labelStyle: TextStyle(
              color: tab.selected ? const Color(0xff181818) : _text,
              fontWeight: FontWeight.w600,
            ),
            selectedColor: _yellow,
            backgroundColor: const Color(0xff1b1f28),
            side: BorderSide(
              color: tab.selected ? _yellow : const Color(0xff343b4a),
            ),
            shape: const StadiumBorder(),
          );
        },
      ),
    );
  }
}

class _IosRightPanelTile extends StatelessWidget {
  const _IosRightPanelTile({
    required this.icon,
    required this.title,
    required this.subtitle,
    this.iconColor = _yellow,
    this.child,
  });

  final IconData icon;
  final String title;
  final String subtitle;
  final Color iconColor;
  final Widget? child;

  @override
  Widget build(BuildContext context) {
    return Container(
      width: double.infinity,
      padding: const EdgeInsets.all(14),
      decoration: BoxDecoration(
        color: const Color(0xff171b24),
        borderRadius: BorderRadius.circular(18),
        border: Border.all(color: const Color(0xff2a3140)),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Icon(icon, color: iconColor, size: 22),
              const SizedBox(width: 12),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      title,
                      maxLines: 2,
                      overflow: TextOverflow.ellipsis,
                      style: const TextStyle(
                        color: _text,
                        fontSize: 15,
                        fontWeight: FontWeight.w600,
                      ),
                    ),
                    if (subtitle.trim().isNotEmpty) ...[
                      const SizedBox(height: 5),
                      Text(
                        subtitle,
                        maxLines: 4,
                        overflow: TextOverflow.ellipsis,
                        style: const TextStyle(
                          color: _muted,
                          fontSize: 13,
                          height: 1.32,
                        ),
                      ),
                    ],
                  ],
                ),
              ),
            ],
          ),
          if (child != null) ...[
            const SizedBox(height: 12),
            child!,
          ],
        ],
      ),
    );
  }
}

class _IosRightPanelAction extends StatelessWidget {
  const _IosRightPanelAction({
    required this.icon,
    required this.title,
    required this.subtitle,
    required this.onPressed,
    this.destructive = false,
  });

  final IconData icon;
  final String title;
  final String subtitle;
  final VoidCallback? onPressed;
  final bool destructive;

  @override
  Widget build(BuildContext context) {
    return Material(
      color: const Color(0xff171b24),
      borderRadius: BorderRadius.circular(18),
      child: InkWell(
        borderRadius: BorderRadius.circular(18),
        onTap: onPressed,
        child: Padding(
          padding: const EdgeInsets.all(14),
          child: Row(
            children: [
              Icon(icon, color: destructive ? _red : _yellow, size: 22),
              const SizedBox(width: 12),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      title,
                      style: TextStyle(
                        color: destructive ? _red : _text,
                        fontSize: 15,
                        fontWeight: FontWeight.w600,
                      ),
                    ),
                    const SizedBox(height: 4),
                    Text(
                      subtitle,
                      maxLines: 2,
                      overflow: TextOverflow.ellipsis,
                      style: const TextStyle(color: _muted, fontSize: 13),
                    ),
                  ],
                ),
              ),
              const Icon(Icons.chevron_right, color: _muted),
            ],
          ),
        ),
      ),
    );
  }
}

class _IosRightPanelEmptyState extends StatelessWidget {
  const _IosRightPanelEmptyState({
    required this.icon,
    required this.title,
    required this.body,
  });

  final IconData icon;
  final String title;
  final String body;

  @override
  Widget build(BuildContext context) {
    return Container(
      width: double.infinity,
      padding: const EdgeInsets.all(18),
      decoration: BoxDecoration(
        color: const Color(0xff171b24),
        borderRadius: BorderRadius.circular(18),
        border: Border.all(color: const Color(0xff2a3140)),
      ),
      child: Column(
        children: [
          Icon(icon, color: _yellow, size: 28),
          const SizedBox(height: 12),
          Text(
            title,
            textAlign: TextAlign.center,
            style: const TextStyle(
              color: _text,
              fontSize: 16,
              fontWeight: FontWeight.w600,
            ),
          ),
          const SizedBox(height: 6),
          Text(
            body,
            textAlign: TextAlign.center,
            style: const TextStyle(color: _muted, fontSize: 13, height: 1.35),
          ),
        ],
      ),
    );
  }
}

class _IosRightPanelMetric {
  const _IosRightPanelMetric({required this.label, required this.value});

  final String label;
  final String value;
}

class _IosRightPanelMetricGrid extends StatelessWidget {
  const _IosRightPanelMetricGrid({required this.metrics});

  final List<_IosRightPanelMetric> metrics;

  @override
  Widget build(BuildContext context) {
    return GridView.builder(
      shrinkWrap: true,
      physics: const NeverScrollableScrollPhysics(),
      itemCount: metrics.length,
      gridDelegate: const SliverGridDelegateWithFixedCrossAxisCount(
        crossAxisCount: 2,
        crossAxisSpacing: 10,
        mainAxisSpacing: 10,
        childAspectRatio: 2.25,
      ),
      itemBuilder: (context, index) {
        final metric = metrics[index];
        return Container(
          padding: const EdgeInsets.all(12),
          decoration: BoxDecoration(
            color: const Color(0xff171b24),
            borderRadius: BorderRadius.circular(16),
            border: Border.all(color: const Color(0xff2a3140)),
          ),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            mainAxisAlignment: MainAxisAlignment.center,
            children: [
              Text(
                metric.label,
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
                style: const TextStyle(color: _muted, fontSize: 11),
              ),
              const SizedBox(height: 5),
              Text(
                metric.value.trim().isEmpty ? 'Unknown' : metric.value,
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
                style: const TextStyle(
                  color: _text,
                  fontSize: 13,
                  fontWeight: FontWeight.w600,
                ),
              ),
            ],
          ),
        );
      },
    );
  }
}
