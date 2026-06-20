part of '../../../main.dart';

enum _IosMobileRightPanelMode { approvals, review, runtime, settings }

extension _TasteCodeIosMobileRightPanel on _TasteCodeIosHomeState {
  Future<void> _openMobileRightPanel({_IosMobileRightPanelMode? mode}) async {
    final initialMode = mode ?? _mobileRightPanelMode;
    _setMobileRightPanelMode(initialMode);
    var panelMode = initialMode;
    await showGeneralDialog<void>(
      context: context,
      barrierColor: Colors.black45,
      barrierDismissible: true,
      barrierLabel: MaterialLocalizations.of(context).modalBarrierDismissLabel,
      transitionDuration: const Duration(milliseconds: 220),
      pageBuilder: (dialogContext, _, __) {
        return StatefulBuilder(
          builder: (context, setPanelState) {
            void selectMode(_IosMobileRightPanelMode nextMode) {
              setPanelState(() {
                panelMode = nextMode;
              });
              _setMobileRightPanelMode(nextMode);
            }

            return _IosRightPanelSheet(
              mode: panelMode,
              tabs: _mobileRightPanelTabs(panelMode, selectMode),
              onClose: () => Navigator.of(dialogContext).maybePop(),
              child: _mobileRightPanelBody(panelMode),
            );
          },
        );
      },
      transitionBuilder: (_, animation, __, child) {
        final curved = CurvedAnimation(
          parent: animation,
          curve: Curves.easeOutCubic,
          reverseCurve: Curves.easeInCubic,
        );
        return SlideTransition(
          position: Tween<Offset>(
            begin: const Offset(1, 0),
            end: Offset.zero,
          ).animate(curved),
          child: child,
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
        icon: Icons.check_circle_outline,
        selected: selectedMode == _IosMobileRightPanelMode.approvals,
        closable: false,
        useCase:
            'Answer permission requests and runtime questions from mobile.',
        guide:
            'Approvals shows only real pending questions. If it is empty, there is nothing to approve.',
        onTap: () => onSelected(_IosMobileRightPanelMode.approvals),
      ),
      RightSidebarTabDescriptor(
        id: 'review',
        mode: _IosMobileRightPanelMode.review,
        label: 'Review',
        icon: Icons.rate_review_outlined,
        selected: selectedMode == _IosMobileRightPanelMode.review,
        closable: false,
        useCase: 'Check recent tool calls and review activity.',
        guide:
            'Review lists recent runtime tools so you can decide whether the agent is making progress or needs correction.',
        onTap: () => onSelected(_IosMobileRightPanelMode.review),
      ),
      RightSidebarTabDescriptor(
        id: 'runtime',
        mode: _IosMobileRightPanelMode.runtime,
        label: 'Runtime',
        icon: Icons.dns_outlined,
        selected: selectedMode == _IosMobileRightPanelMode.runtime,
        closable: false,
        useCase:
            'See connection, workspace, provider, permission, and push status.',
        guide:
            'Runtime is a live status view. Refresh it when the connection, provider, or push registration looks stale.',
        onTap: () => onSelected(_IosMobileRightPanelMode.runtime),
      ),
      RightSidebarTabDescriptor(
        id: 'settings',
        mode: _IosMobileRightPanelMode.settings,
        label: 'Settings',
        icon: Icons.tune_rounded,
        selected: selectedMode == _IosMobileRightPanelMode.settings,
        closable: false,
        useCase:
            'Refresh runtime, register push, or forget the paired runtime.',
        guide:
            'Settings contains actions, not instructions. Use the info icon for guidance, then run only the action you need.',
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
        icon: Icons.check_circle_outline,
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
                    ? Icons.sync_rounded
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
          icon: _refreshing
              ? Icons.sync_rounded
              : Icons.power_settings_new_rounded,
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
                : const Icon(Icons.refresh_rounded, size: _iosSmallIconSize),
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
          icon: Icons.refresh_rounded,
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
    required this.onClose,
    required this.child,
  });

  final _IosMobileRightPanelMode mode;
  final List<RightSidebarTabDescriptor<_IosMobileRightPanelMode>> tabs;
  final VoidCallback onClose;
  final Widget child;

  @override
  Widget build(BuildContext context) {
    final screenWidth = MediaQuery.sizeOf(context).width;
    final panelWidth = math.min(screenWidth * 0.92, 430.0);
    return Align(
      alignment: Alignment.centerRight,
      child: Material(
        color: Colors.transparent,
        child: SafeArea(
          left: false,
          child: Container(
            key: const ValueKey('ios-right-panel'),
            width: panelWidth,
            height: double.infinity,
            decoration: const BoxDecoration(
              color: _sidebarBackground,
              border: Border(left: BorderSide(color: _line)),
            ),
            child: Column(
              children: [
                Padding(
                  padding: const EdgeInsets.fromLTRB(20, 14, 8, 8),
                  child: Row(
                    children: [
                      const Icon(
                        Icons.vertical_split_outlined,
                        color: _muted,
                        size: _iosActionIconSize,
                      ),
                      const SizedBox(width: 10),
                      const Expanded(
                        child: Text(
                          'Right panel',
                          style: TextStyle(
                            color: _text,
                            fontSize: 20,
                            fontWeight: FontWeight.w700,
                          ),
                        ),
                      ),
                      IconButton(
                        tooltip: 'Close',
                        onPressed: onClose,
                        icon: const Icon(
                          Icons.close_rounded,
                          color: _muted,
                          size: _iosActionIconSize,
                        ),
                      ),
                    ],
                  ),
                ),
                _IosRightPanelTabBar(tabs: tabs),
                _IosRightPanelUseCase(tabs: tabs),
                Expanded(
                  child: SingleChildScrollView(
                    padding: const EdgeInsets.fromLTRB(20, 18, 20, 28),
                    child: child,
                  ),
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }
}

class _IosRightPanelUseCase extends StatelessWidget {
  const _IosRightPanelUseCase({required this.tabs});

  final List<RightSidebarTabDescriptor<_IosMobileRightPanelMode>> tabs;

  @override
  Widget build(BuildContext context) {
    final tab = tabs
        .where((tab) => tab.selected)
        .cast<RightSidebarTabDescriptor<_IosMobileRightPanelMode>?>()
        .firstOrNull;
    final useCase = (tab?.useCase ?? '').trim();
    if (tab == null || useCase.isEmpty) {
      return const SizedBox.shrink();
    }
    return Padding(
      padding: const EdgeInsets.fromLTRB(20, 8, 12, 0),
      child: Row(
        children: [
          Icon(tab.icon, color: _yellow, size: _iosSmallIconSize),
          const SizedBox(width: 8),
          Expanded(
            child: Text(
              useCase,
              maxLines: 2,
              overflow: TextOverflow.ellipsis,
              style: const TextStyle(color: _muted, fontSize: 13, height: 1.25),
            ),
          ),
          if ((tab.guide ?? '').trim().isNotEmpty)
            IconButton(
              key: ValueKey('ios-right-panel-info-${tab.id}'),
              tooltip: 'About ${tab.label}',
              onPressed: () => _showIosRightPanelGuide(context, tab),
              icon: const Icon(Icons.info_outline_rounded, color: _muted),
            ),
        ],
      ),
    );
  }
}

Future<void> _showIosRightPanelGuide(
  BuildContext context,
  RightSidebarTabDescriptor<_IosMobileRightPanelMode> tab,
) {
  return showModalBottomSheet<void>(
    context: context,
    backgroundColor: _surface,
    showDragHandle: true,
    builder: (context) => Padding(
      padding: const EdgeInsets.fromLTRB(20, 8, 20, 28),
      child: Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              Icon(tab.icon, color: _yellow),
              const SizedBox(width: 10),
              Text(
                tab.label,
                style: const TextStyle(
                  color: _text,
                  fontSize: 18,
                  fontWeight: FontWeight.w600,
                ),
              ),
            ],
          ),
          const SizedBox(height: 14),
          Text(
            tab.useCase ?? '',
            style: const TextStyle(color: _text, fontSize: 14, height: 1.35),
          ),
          const SizedBox(height: 14),
          Text(
            tab.guide ?? 'No guide is available for this tab yet.',
            style: const TextStyle(color: _muted, fontSize: 13, height: 1.35),
          ),
        ],
      ),
    ),
  );
}

class _IosRightPanelTabBar extends StatelessWidget {
  const _IosRightPanelTabBar({required this.tabs});

  final List<RightSidebarTabDescriptor<_IosMobileRightPanelMode>> tabs;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.symmetric(horizontal: 20),
      child: Align(
        alignment: Alignment.centerLeft,
        child: Wrap(
          spacing: 8,
          runSpacing: 8,
          children: [
            for (final tab in tabs)
              ChoiceChip(
                selected: tab.selected,
                onSelected: (_) => tab.onTap?.call(),
                showCheckmark: false,
                avatar: Icon(
                  tab.icon,
                  size: _iosSmallIconSize,
                  color: tab.selected ? _yellow : _muted,
                ),
                label: Text(tab.label),
                labelStyle: TextStyle(
                  color: tab.selected ? _yellow : _text,
                  fontWeight: FontWeight.w600,
                ),
                selectedColor: Colors.transparent,
                backgroundColor: Colors.transparent,
                side: BorderSide.none,
                shape: const StadiumBorder(),
              ),
          ],
        ),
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
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Icon(icon, color: iconColor, size: _iosActionIconSize),
              const SizedBox(width: 10),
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
      color: Colors.transparent,
      child: InkWell(
        borderRadius: BorderRadius.circular(12),
        onTap: onPressed,
        child: Padding(
          padding: const EdgeInsets.all(14),
          child: Row(
            children: [
              Icon(
                icon,
                color: destructive ? _red : _yellow,
                size: _iosActionIconSize,
              ),
              const SizedBox(width: 10),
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
              const Icon(
                Icons.chevron_right_rounded,
                color: _muted,
                size: _iosActionIconSize,
              ),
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
      child: Column(
        children: [
          Icon(icon, color: _yellow, size: _iosNavIconSize),
          const SizedBox(height: 10),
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
