// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of '../../tastecode_ui.dart';

class _ProviderTokenUsagePanel extends StatefulWidget {
  const _ProviderTokenUsagePanel({
    required this.probe,
    required this.activeModelRoute,
    required this.providerChoices,
    required this.modelChoices,
    required this.onRefresh,
  });

  final ProviderUsageProbe probe;
  final ChatModelRoute activeModelRoute;
  final List<RuntimeProviderChoice> providerChoices;
  final List<String> modelChoices;
  final Future<void> Function() onRefresh;

  @override
  State<_ProviderTokenUsagePanel> createState() =>
      _ProviderTokenUsagePanelState();
}

class _ProviderTokenUsagePanelState extends State<_ProviderTokenUsagePanel> {
  String _selectedProviderId = '';
  String _selectedModel = '';
  bool _followsComposerRoute = true;
  Timer? _pollTimer;

  @override
  void initState() {
    super.initState();
    _syncFromComposerRoute(force: true);
    _startPolling();
  }

  @override
  void didUpdateWidget(covariant _ProviderTokenUsagePanel oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (oldWidget.onRefresh != widget.onRefresh) {
      _startPolling();
    }
    if (_followsComposerRoute &&
        oldWidget.activeModelRoute != widget.activeModelRoute) {
      _syncFromComposerRoute(force: true);
    } else {
      _ensureSelectionStillExists();
    }
  }

  @override
  void dispose() {
    _pollTimer?.cancel();
    super.dispose();
  }

  void _startPolling() {
    _pollTimer?.cancel();
    unawaited(widget.onRefresh());
    _pollTimer = Timer.periodic(ProviderUsageProbe.defaultPollInterval, (_) {
      if (!mounted || widget.probe.loading) return;
      unawaited(widget.onRefresh());
    });
  }

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;
    final monitorProvider = _selectedProviderChoice();
    final latest = _usageForSelectedProvider(latest: true);
    final lifetime = _usageForSelectedProvider(latest: false);
    final providers = _providerRows();
    final total = lifetime.hasReportedUsage ? lifetime : latest;
    final hasUsage = total.hasReportedUsage || providers.isNotEmpty;
    final modelLabel =
        _selectedModel.trim().isEmpty ? 'all models' : _selectedModel;
    return Column(
      children: [
        Padding(
          padding: const EdgeInsets.fromLTRB(10, 8, 10, 6),
          child: Row(
            children: [
              const Icon(Icons.query_stats_outlined, size: 16, color: tcGreen),
              const SizedBox(width: 8),
              Expanded(
                child: Text(
                  hasUsage
                      ? 'Monitoring ${_providerLabel(monitorProvider)}'
                      : 'Token usage ready',
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(
                    color: palette.text,
                    fontWeight: tcAppFontWeight,
                  ),
                ),
              ),
              if (widget.probe.updatedAt != null)
                Text(
                  _relativeAge(widget.probe.updatedAt!),
                  style: TextStyle(
                    color: palette.muted,
                    fontSize: tcRightPanelSmallFontSize,
                  ),
                ),
              const SizedBox(width: 6),
              _RightPanelIconButton(
                tooltip: 'Refresh provider token usage',
                onPressed: widget.probe.loading ? null : widget.onRefresh,
                icon: widget.probe.loading ? Icons.sync : Icons.refresh,
              ),
            ],
          ),
        ),
        Expanded(
          child: CustomScrollView(
            slivers: [
              SliverPadding(
                padding: const EdgeInsets.fromLTRB(10, 0, 10, 12),
                sliver: SliverList(
                  delegate: SliverChildListDelegate([
                    _ProviderUsageMonitorSelector(
                      providerChoices: widget.providerChoices,
                      modelChoices: widget.modelChoices,
                      selectedProviderId: _selectedProviderId,
                      selectedModel: _selectedModel,
                      followsComposerRoute: _followsComposerRoute,
                      composerRouteLabel: widget.activeModelRoute.displayLabel,
                      onFollowComposer: _followComposerRoute,
                      onProviderSelected: _selectProvider,
                      onModelSelected: _selectModel,
                    ),
                    const SizedBox(height: 10),
                    if (!hasUsage)
                      _VLLMMonitorNotice(
                        icon: Icons.hourglass_empty,
                        color: palette.muted,
                        text:
                            'No token metrics yet for ${_providerLabel(monitorProvider)} · $modelLabel. Run a chat turn or select another provider to monitor.',
                      ),
                    _ProviderUsageSummaryGrid(
                        latest: latest, lifetime: lifetime),
                    const SizedBox(height: 10),
                    const _DiagnosticsSectionTitle(
                        text: 'Input vs output history'),
                    _ProviderTokenUsageChart(usage: total),
                    const SizedBox(height: 10),
                    const _DiagnosticsSectionTitle(text: 'Provider breakdown'),
                  ]),
                ),
              ),
              if (providers.isEmpty)
                SliverPadding(
                  padding: const EdgeInsets.fromLTRB(10, 0, 10, 12),
                  sliver: SliverToBoxAdapter(
                    child: _VLLMMonitorNotice(
                      icon: Icons.data_usage,
                      color: palette.muted,
                      text: 'Waiting for provider-level token counters…',
                    ),
                  ),
                )
              else
                SliverPadding(
                  padding: const EdgeInsets.fromLTRB(10, 0, 10, 12),
                  sliver: SliverList.builder(
                    itemCount: providers.length,
                    itemBuilder: (context, index) =>
                        _ProviderUsageRow(row: providers[index]),
                  ),
                ),
              SliverPadding(
                padding: const EdgeInsets.fromLTRB(10, 0, 10, 12),
                sliver: SliverList(
                  delegate: SliverChildListDelegate([
                    const SizedBox(height: 10),
                    const _DiagnosticsSectionTitle(text: 'Monitored route'),
                    _DiagnosticsKvBlock(entries: [
                      _DiagnosticsKvEntry(
                        label: 'provider',
                        value: _providerLabel(monitorProvider),
                      ),
                      _DiagnosticsKvEntry(
                        label: 'model',
                        value: modelLabel,
                      ),
                      _DiagnosticsKvEntry(
                        label: 'source',
                        value: _followsComposerRoute
                            ? 'chat composer'
                            : 'manual selection',
                      ),
                      _DiagnosticsKvEntry(
                        label: 'requests',
                        value: _compactNumber(total.requests),
                      ),
                    ]),
                  ]),
                ),
              ),
            ],
          ),
        ),
      ],
    );
  }

  void _syncFromComposerRoute({bool force = false}) {
    if (!force && !_followsComposerRoute) return;
    final route = widget.activeModelRoute;
    final providerId =
        _matchingProviderId(route.providerId, route.providerLabel);
    _selectedProviderId = providerId;
    _selectedModel = route.model.trim();
  }

  void _followComposerRoute() {
    setState(() {
      _followsComposerRoute = true;
      _syncFromComposerRoute(force: true);
    });
  }

  void _selectProvider(String providerId) {
    setState(() {
      _followsComposerRoute = false;
      _selectedProviderId = providerId;
      final provider = _selectedProviderChoice();
      final providerDefaultModel = provider?.model.trim() ?? '';
      if (providerDefaultModel.isNotEmpty) {
        _selectedModel = providerDefaultModel;
      } else if (!widget.modelChoices.contains(_selectedModel)) {
        _selectedModel =
            widget.modelChoices.isEmpty ? '' : widget.modelChoices.first;
      }
    });
  }

  void _selectModel(String model) {
    setState(() {
      _followsComposerRoute = false;
      _selectedModel = model;
    });
  }

  void _ensureSelectionStillExists() {
    if (_selectedProviderId.isEmpty || widget.providerChoices.isEmpty) return;
    if (widget.providerChoices
        .any((choice) => choice.id == _selectedProviderId)) {
      return;
    }
    _selectedProviderId = widget.providerChoices.first.id;
  }

  RuntimeProviderChoice? _selectedProviderChoice() {
    for (final choice in widget.providerChoices) {
      if (choice.id == _selectedProviderId) return choice;
    }
    if (widget.providerChoices.isNotEmpty) return widget.providerChoices.first;
    return null;
  }

  RuntimeProviderUsage _usageForSelectedProvider({required bool latest}) {
    final provider = _selectedProviderChoice();
    if (provider == null) {
      return latest
          ? widget.probe.latestTotalUsage
          : widget.probe.lifetimeTotalUsage;
    }
    final usage = latest
        ? widget.probe.usageFor(provider.id, type: provider.type)
        : widget.probe.lifetimeUsageFor(provider.id, type: provider.type);
    return usage ?? RuntimeProviderUsage.empty;
  }

  String _matchingProviderId(String providerId, String providerLabel) {
    final id = providerId.trim().toLowerCase();
    final label = providerLabel.trim().toLowerCase();
    for (final choice in widget.providerChoices) {
      final keys = [choice.id, choice.label, choice.type, choice.provider]
          .map((value) => value.trim().toLowerCase());
      if (keys.contains(id) || (label.isNotEmpty && keys.contains(label))) {
        return choice.id;
      }
    }
    if (providerId.trim().isNotEmpty) return providerId.trim();
    return widget.providerChoices.isEmpty
        ? ''
        : widget.providerChoices.first.id;
  }

  String _providerLabel(RuntimeProviderChoice? provider) {
    if (provider != null) return provider.displayName;
    return _selectedProviderId.trim().isEmpty
        ? 'all providers'
        : _selectedProviderId;
  }

  List<_ProviderUsageRowData> _providerRows() {
    final provider = _selectedProviderChoice();
    if (provider != null) {
      return [
        _ProviderUsageRowData(
          providerId: provider.displayName,
          latest: widget.probe.usageFor(provider.id, type: provider.type) ??
              RuntimeProviderUsage.empty,
          lifetime:
              widget.probe.lifetimeUsageFor(provider.id, type: provider.type) ??
                  RuntimeProviderUsage.empty,
        ),
      ];
    }
    final keys = <String>{
      ...widget.probe.lifetimeUsageByProviderId.keys,
      ...widget.probe.latestUsageByProviderId.keys,
    }.toList()
      ..sort();
    return [
      for (final key in keys)
        _ProviderUsageRowData(
          providerId: key,
          latest: widget.probe.latestUsageByProviderId[key] ??
              RuntimeProviderUsage.empty,
          lifetime: widget.probe.lifetimeUsageByProviderId[key] ??
              RuntimeProviderUsage.empty,
        ),
    ];
  }

  String _relativeAge(DateTime at) {
    final delta = DateTime.now().difference(at);
    if (delta.inSeconds < 1) return 'now';
    if (delta.inMinutes < 1) return '${delta.inSeconds}s ago';
    if (delta.inHours < 1) return '${delta.inMinutes}m ago';
    return '${delta.inHours}h ago';
  }
}

class _ProviderUsageMonitorSelector extends StatelessWidget {
  const _ProviderUsageMonitorSelector({
    required this.providerChoices,
    required this.modelChoices,
    required this.selectedProviderId,
    required this.selectedModel,
    required this.followsComposerRoute,
    required this.composerRouteLabel,
    required this.onFollowComposer,
    required this.onProviderSelected,
    required this.onModelSelected,
  });

  final List<RuntimeProviderChoice> providerChoices;
  final List<String> modelChoices;
  final String selectedProviderId;
  final String selectedModel;
  final bool followsComposerRoute;
  final String composerRouteLabel;
  final VoidCallback onFollowComposer;
  final ValueChanged<String> onProviderSelected;
  final ValueChanged<String> onModelSelected;

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;
    final providerValue =
        providerChoices.any((choice) => choice.id == selectedProviderId)
            ? selectedProviderId
            : (providerChoices.isEmpty ? '' : providerChoices.first.id);
    final modelOptions = <String>{
      if (selectedModel.trim().isNotEmpty) selectedModel.trim(),
      ...modelChoices
          .map((model) => model.trim())
          .where((model) => model.isNotEmpty),
    }.toList();
    return Container(
      padding: const EdgeInsets.all(10),
      decoration: BoxDecoration(
        color: palette.surface,
        borderRadius: BorderRadius.circular(12),
        border: Border.all(color: palette.line),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              Expanded(
                child: Text(
                  'Monitor provider/model',
                  style: TextStyle(
                    color: palette.text,
                    fontWeight: tcAppStrongFontWeight,
                    fontSize: tcRightPanelBaseFontSize,
                  ),
                ),
              ),
              TextButton.icon(
                onPressed: onFollowComposer,
                icon: Icon(
                  followsComposerRoute ? Icons.link : Icons.link_off,
                  size: 14,
                ),
                label: Text(followsComposerRoute
                    ? 'Following composer'
                    : 'Use composer'),
              ),
            ],
          ),
          if (composerRouteLabel.trim().isNotEmpty) ...[
            const SizedBox(height: 2),
            Text(
              'Composer: $composerRouteLabel',
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: TextStyle(
                color: palette.muted,
                fontSize: tcRightPanelSmallFontSize,
              ),
            ),
          ],
          const SizedBox(height: 8),
          DropdownButtonFormField<String>(
            initialValue: providerValue.isEmpty ? null : providerValue,
            isExpanded: true,
            decoration: const InputDecoration(
              labelText: 'Provider to monitor',
              isDense: true,
              border: OutlineInputBorder(),
            ),
            items: [
              for (final choice in providerChoices)
                DropdownMenuItem<String>(
                  value: choice.id,
                  child: Text(choice.displayName),
                ),
            ],
            onChanged: providerChoices.isEmpty
                ? null
                : (value) {
                    if (value != null) onProviderSelected(value);
                  },
          ),
          const SizedBox(height: 8),
          DropdownButtonFormField<String>(
            initialValue: selectedModel.trim().isEmpty ||
                    !modelOptions.contains(selectedModel.trim())
                ? null
                : selectedModel.trim(),
            isExpanded: true,
            decoration: const InputDecoration(
              labelText: 'Model to monitor',
              helperText:
                  'Provider counters are shown; model is tracked for the selected route.',
              isDense: true,
              border: OutlineInputBorder(),
            ),
            items: [
              for (final model in modelOptions)
                DropdownMenuItem<String>(
                  value: model,
                  child: Text(model),
                ),
            ],
            onChanged: modelOptions.isEmpty
                ? null
                : (value) {
                    if (value != null) onModelSelected(value);
                  },
          ),
        ],
      ),
    );
  }
}

class _ProviderUsageSummaryGrid extends StatelessWidget {
  const _ProviderUsageSummaryGrid(
      {required this.latest, required this.lifetime});

  final RuntimeProviderUsage latest;
  final RuntimeProviderUsage lifetime;

  @override
  Widget build(BuildContext context) {
    return Wrap(
      spacing: 8,
      runSpacing: 8,
      children: [
        _TokenUsageMetricCard(
          label: 'Total history',
          value: _compactNumber(lifetime.displayTotalTokens),
          icon: Icons.history,
          color: tcGreen,
        ),
        _TokenUsageMetricCard(
          label: 'Input history',
          value: _compactNumber(lifetime.inputTokens),
          icon: Icons.call_received,
          color: tcBlue,
        ),
        _TokenUsageMetricCard(
          label: 'Output history',
          value: _compactNumber(lifetime.outputTokens),
          icon: Icons.call_made,
          color: tcYellow,
        ),
        _TokenUsageMetricCard(
          label: 'Realtime total',
          value: _compactNumber(latest.displayTotalTokens),
          icon: Icons.bolt,
          color: const Color(0xffa78bfa),
        ),
      ],
    );
  }
}

class _TokenUsageMetricCard extends StatelessWidget {
  const _TokenUsageMetricCard({
    required this.label,
    required this.value,
    required this.icon,
    required this.color,
  });

  final String label;
  final String value;
  final IconData icon;
  final Color color;

  @override
  Widget build(BuildContext context) {
    return Container(
      width: 132,
      padding: const EdgeInsets.all(10),
      decoration: BoxDecoration(
        color: context.tcPalette.surface,
        borderRadius: BorderRadius.circular(12),
        border: Border.all(color: context.tcPalette.line),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Icon(icon, size: 15, color: color),
          const SizedBox(height: 8),
          Text(value,
              style: TextStyle(
                color: context.tcPalette.text,
                fontSize: 18,
                fontWeight: FontWeight.w700,
              )),
          const SizedBox(height: 2),
          Text(label,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: TextStyle(
                color: context.tcPalette.muted,
                fontSize: tcRightPanelSmallFontSize,
              )),
        ],
      ),
    );
  }
}

class _ProviderTokenUsageChart extends StatelessWidget {
  const _ProviderTokenUsageChart({required this.usage});

  final RuntimeProviderUsage usage;

  @override
  Widget build(BuildContext context) {
    final input = usage.inputTokens;
    final output = usage.outputTokens;
    final visibleTotal = input + output;
    final scaleTotal = mathMax(1, visibleTotal);
    final hasTokenSplit = visibleTotal > 0;
    final inputFlex = _tokenUsageRatioFlex(input, visibleTotal);
    final outputFlex = _tokenUsageRatioFlex(output, visibleTotal);
    return Container(
      padding: const EdgeInsets.all(12),
      decoration: BoxDecoration(
        color: context.tcPalette.surface,
        borderRadius: BorderRadius.circular(12),
        border: Border.all(color: context.tcPalette.line),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          SizedBox(
            height: 112,
            child: Row(
              crossAxisAlignment: CrossAxisAlignment.end,
              children: [
                _UsageBar(
                    label: 'Input',
                    value: input,
                    total: scaleTotal,
                    color: tcBlue),
                const SizedBox(width: 12),
                _UsageBar(
                    label: 'Output',
                    value: output,
                    total: scaleTotal,
                    color: tcYellow),
              ],
            ),
          ),
          const SizedBox(height: 10),
          ClipRRect(
            borderRadius: BorderRadius.circular(999),
            child: hasTokenSplit
                ? Row(
                    children: [
                      if (inputFlex > 0)
                        Expanded(
                          flex: inputFlex,
                          child: Container(height: 8, color: tcBlue),
                        ),
                      if (outputFlex > 0)
                        Expanded(
                          flex: outputFlex,
                          child: Container(height: 8, color: tcYellow),
                        ),
                    ],
                  )
                : Container(
                    height: 8,
                    color: context.tcPalette.line.withValues(alpha: 0.55),
                  ),
          ),
        ],
      ),
    );
  }
}

int _tokenUsageRatioFlex(int value, int total) {
  if (value <= 0 || total <= 0) return 0;
  return mathMax(1, ((value / total) * 1000).round());
}

class _UsageBar extends StatelessWidget {
  const _UsageBar({
    required this.label,
    required this.value,
    required this.total,
    required this.color,
  });

  final String label;
  final int value;
  final int total;
  final Color color;

  @override
  Widget build(BuildContext context) {
    final fraction = value <= 0 ? 0.04 : value / total;
    return Expanded(
      child: Column(
        mainAxisAlignment: MainAxisAlignment.end,
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Text(_compactNumber(value),
              textAlign: TextAlign.center,
              style: TextStyle(color: context.tcPalette.text, fontSize: 11)),
          const SizedBox(height: 4),
          Expanded(
            child: Align(
              alignment: Alignment.bottomCenter,
              child: FractionallySizedBox(
                heightFactor: fraction.clamp(0.04, 1.0),
                widthFactor: 1,
                child: DecoratedBox(
                  decoration: BoxDecoration(
                    color: color.withValues(alpha: 0.78),
                    borderRadius: BorderRadius.circular(8),
                  ),
                ),
              ),
            ),
          ),
          const SizedBox(height: 5),
          Text(label,
              textAlign: TextAlign.center,
              style: TextStyle(color: context.tcPalette.muted, fontSize: 11)),
        ],
      ),
    );
  }
}

class _ProviderUsageRowData {
  const _ProviderUsageRowData({
    required this.providerId,
    required this.latest,
    required this.lifetime,
  });
  final String providerId;
  final RuntimeProviderUsage latest;
  final RuntimeProviderUsage lifetime;
}

class _ProviderUsageRow extends StatelessWidget {
  const _ProviderUsageRow({required this.row});
  final _ProviderUsageRowData row;

  @override
  Widget build(BuildContext context) {
    final usage = row.lifetime.hasReportedUsage ? row.lifetime : row.latest;
    final visibleTotal = usage.inputTokens + usage.outputTokens;
    final inputFlex = _tokenUsageRatioFlex(usage.inputTokens, visibleTotal);
    final outputFlex = _tokenUsageRatioFlex(usage.outputTokens, visibleTotal);
    final hasTokenSplit = visibleTotal > 0;
    return Container(
      margin: const EdgeInsets.only(bottom: 8),
      padding: const EdgeInsets.all(10),
      decoration: BoxDecoration(
        color: context.tcPalette.surface,
        borderRadius: BorderRadius.circular(10),
        border: Border.all(color: context.tcPalette.line),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(children: [
            Expanded(
                child: Text(row.providerId,
                    style: TextStyle(
                        color: context.tcPalette.text,
                        fontWeight: tcAppFontWeight))),
            Text('${_compactNumber(row.latest.displayTotalTokens)} live',
                style: TextStyle(color: context.tcPalette.muted, fontSize: 11)),
          ]),
          const SizedBox(height: 8),
          ClipRRect(
            borderRadius: BorderRadius.circular(999),
            child: hasTokenSplit
                ? Row(children: [
                    if (inputFlex > 0)
                      Expanded(
                          flex: inputFlex,
                          child: Container(height: 6, color: tcBlue)),
                    if (outputFlex > 0)
                      Expanded(
                          flex: outputFlex,
                          child: Container(height: 6, color: tcYellow)),
                  ])
                : Container(
                    height: 6,
                    color: context.tcPalette.line.withValues(alpha: 0.55),
                  ),
          ),
          const SizedBox(height: 6),
          Text(
              'in ${_compactNumber(usage.inputTokens)} · out ${_compactNumber(usage.outputTokens)} · total ${_compactNumber(usage.displayTotalTokens)} · ${_compactNumber(usage.requests)} req',
              style: TextStyle(color: context.tcPalette.muted, fontSize: 11)),
        ],
      ),
    );
  }
}

String _compactNumber(int value) {
  if (value >= 1000000) {
    return '${(value / 1000000).toStringAsFixed(value >= 10000000 ? 0 : 1)}M';
  }
  if (value >= 1000) {
    return '${(value / 1000).toStringAsFixed(value >= 10000 ? 0 : 1)}K';
  }
  return value.toString();
}
