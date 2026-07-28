// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of '../../tastecode_ui.dart';

extension _ProviderAgentBrainView on _ProviderSettingsPanelState {
  // MARK: - Panel Builder (matching providers page style)

  Widget _agentBrainsPanel({
    required Widget child,
    double? padding,
    bool elevated = false,
  }) {
    return Container(
      padding: EdgeInsets.all(padding ?? 12),
      decoration: BoxDecoration(
        color: elevated
            ? context.tcPalette.surface.withValues(alpha: 0.30)
            : context.tcPalette.surface.withValues(alpha: 0.42),
        borderRadius: BorderRadius.circular(10),
        border: Border.all(
          color:
              context.tcPalette.line.withValues(alpha: elevated ? 0.24 : 0.20),
          width: elevated ? 0.5 : 0.4,
        ),
      ),
      child: child,
    );
  }

  // MARK: - Main Section Builder

  Widget _buildAgentBrainsSection() {
    final disabled = widget.disabled || widget.saving;
    final configured =
        _roleDrafts.where((draft) => draft.modelEntryIds.isNotEmpty).length;
    final totalFallbacks = _roleDrafts.fold<int>(
      0,
      (count, draft) => count + draft.modelEntryIds.length,
    );
    final hasModels = _models.isNotEmpty;
    final canAutoFill = !disabled &&
        hasModels &&
        configured < _roleDrafts.length &&
        _hasAssignableAgentBrainModel;
    return LayoutBuilder(
      builder: (context, constraints) {
        final compact = constraints.maxWidth < 760;
        final phone = constraints.maxWidth < 560;
        final titleBlock = Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Text(
              'Agent Brains',
              style: TextStyle(
                color: context.tcPalette.text,
                fontSize: 15,
                fontWeight: FontWeight.w600,
                letterSpacing: -0.2,
                fontFeatures: const [FontFeature.enable('calt')],
              ),
            ),
            const SizedBox(height: 4),
            Text(
              'Route each kind of work to a primary model and ordered fallbacks.',
              maxLines: phone ? 3 : (compact ? 2 : 1),
              overflow: TextOverflow.ellipsis,
              style: TextStyle(
                color: context.tcPalette.muted,
                fontSize: 12,
                height: 1.35,
                fontFeatures: const [FontFeature.enable('calt')],
              ),
            ),
          ],
        );
        final actionButtons = Wrap(
          spacing: 6,
          runSpacing: 6,
          alignment: phone ? WrapAlignment.start : WrapAlignment.end,
          children: [
            _ProviderActionButton(
              tooltip: 'Choose recommended models for empty agents',
              icon: Icons.auto_fix_high_rounded,
              label: phone ? 'Auto fill' : (compact ? '' : 'Auto fill'),
              onPressed: canAutoFill ? _autoFillAgentBrains : null,
            ),
            _ProviderActionButton(
              tooltip: 'Clear all agent brain assignments',
              icon: Icons.cleaning_services_rounded,
              label: phone ? 'Clear' : (compact ? '' : 'Clear'),
              onPressed:
                  !disabled && totalFallbacks > 0 ? _clearAgentBrains : null,
            ),
          ],
        );
        return Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            _agentBrainsPanel(
              elevated: true,
              padding: phone ? 10 : 12,
              child: phone
                  ? Column(
                      crossAxisAlignment: CrossAxisAlignment.stretch,
                      children: [
                        titleBlock,
                        const SizedBox(height: 10),
                        actionButtons,
                      ],
                    )
                  : Row(
                      children: [
                        Expanded(child: titleBlock),
                        const SizedBox(width: 12),
                        if (!compact) ...[
                          _AgentBrainSummaryPill(
                            label: '$configured/${_roleDrafts.length} ready',
                            icon: Icons.task_alt_rounded,
                          ),
                          const SizedBox(width: 8),
                          _AgentBrainSummaryPill(
                            label: '$totalFallbacks assigned',
                            icon: Icons.layers_rounded,
                          ),
                          const SizedBox(width: 12),
                        ],
                        actionButtons,
                      ],
                    ),
            ),
            const SizedBox(height: 10),
            _buildAgentBrainsProviderUsageSummary(),
            if (compact) ...[
              const SizedBox(height: 8),
              Wrap(
                spacing: 6,
                runSpacing: 6,
                children: [
                  _AgentBrainSummaryPill(
                    label: '$configured/${_roleDrafts.length} ready',
                    icon: Icons.task_alt_rounded,
                  ),
                  _AgentBrainSummaryPill(
                    label: '$totalFallbacks assigned',
                    icon: Icons.layers_rounded,
                  ),
                ],
              ),
            ],
            if (!hasModels) ...[
              const SizedBox(height: 10),
              _AgentBrainEmptyState(
                onProvidersTap: () =>
                    _setProviderState(() => _selectedBrainTab = 'provider'),
              ),
            ] else ...[
              const SizedBox(height: 10),
              Container(
                decoration: BoxDecoration(
                  color: context.tcPalette.surface,
                  borderRadius: BorderRadius.circular(8),
                  border: Border.all(
                    color: context.tcPalette.line.withValues(alpha: 0.28),
                  ),
                ),
                child: Column(
                  children: [
                    for (var index = 0; index < _roleDrafts.length; index++)
                      _buildAgentRoleRow(
                        _roleDrafts[index],
                        disabled: disabled,
                        showDivider: index != _roleDrafts.length - 1,
                      ),
                  ],
                ),
              ),
            ],
          ],
        );
      },
    );
  }

  Widget _buildAgentBrainsProviderUsageSummary() {
    final assignedModelIds = <String>{
      for (final draft in _roleDrafts) ...draft.modelEntryIds,
    };
    final assignedProviderIds = <String>{};
    for (final model in _models) {
      if (assignedModelIds.contains(model.id)) {
        assignedProviderIds.add(model.providerId);
      }
    }

    var inputTokens = 0;
    var outputTokens = 0;
    var totalTokens = 0;
    var requests = 0;
    var providersWithUsage = 0;
    String latestUpdatedAt = '';
    for (final provider in _providers) {
      if (assignedProviderIds.isNotEmpty &&
          !assignedProviderIds.contains(provider.id)) {
        continue;
      }
      final usage = provider.usage;
      if (usage.hasReportedUsage) {
        providersWithUsage += 1;
      }
      inputTokens += usage.inputTokens;
      outputTokens += usage.outputTokens;
      totalTokens += usage.displayTotalTokens;
      requests += usage.requests;
      if (usage.updatedAt.trim().isNotEmpty) {
        latestUpdatedAt = usage.updatedAt.trim();
      }
    }

    final hasUsage = inputTokens > 0 ||
        outputTokens > 0 ||
        totalTokens > 0 ||
        requests > 0 ||
        providersWithUsage > 0;
    final providerScope = assignedProviderIds.isEmpty
        ? 'all configured providers'
        : '${assignedProviderIds.length} assigned provider${assignedProviderIds.length == 1 ? '' : 's'}';
    final title =
        hasUsage ? 'Provider token usage' : 'Provider token usage ready';
    final subtitle = hasUsage
        ? 'Latest runtime usage across $providerScope.'
        : 'Run an agent turn to populate token usage for assigned providers.';

    return Container(
      padding: const EdgeInsets.all(14),
      decoration: BoxDecoration(
        color: context.tcPalette.surface.withValues(alpha: 0.72),
        borderRadius: BorderRadius.circular(12),
        border: Border.all(
          color: context.tcPalette.line.withValues(alpha: 0.40),
        ),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Row(
            children: [
              Container(
                width: 30,
                height: 30,
                decoration: BoxDecoration(
                  color: context.tcPalette.selectedFill.withValues(alpha: 0.26),
                  borderRadius: BorderRadius.circular(9),
                ),
                child: Icon(
                  Icons.query_stats_rounded,
                  size: 17,
                  color: context.tcPalette.rightPanelTabSelectedForeground,
                ),
              ),
              const SizedBox(width: 10),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      title,
                      style: TextStyle(
                        color: context.tcPalette.text,
                        fontSize: 13,
                        fontWeight: tcAppFontWeight,
                      ),
                    ),
                    const SizedBox(height: 2),
                    Text(
                      subtitle,
                      maxLines: 2,
                      overflow: TextOverflow.ellipsis,
                      style: TextStyle(
                        color: context.tcPalette.muted,
                        fontSize: 11,
                        height: 1.25,
                      ),
                    ),
                  ],
                ),
              ),
            ],
          ),
          const SizedBox(height: 12),
          LayoutBuilder(
            builder: (context, constraints) {
              final compact = constraints.maxWidth < 620;
              final cards = [
                _ProviderUsageMetricCard(
                  label: 'Total tokens',
                  value: _formatProviderTokenCount(totalTokens),
                  icon: Icons.token_rounded,
                ),
                _ProviderUsageMetricCard(
                  label: 'Input',
                  value: _formatProviderTokenCount(inputTokens),
                  icon: Icons.call_received_rounded,
                ),
                _ProviderUsageMetricCard(
                  label: 'Output',
                  value: _formatProviderTokenCount(outputTokens),
                  icon: Icons.call_made_rounded,
                ),
                _ProviderUsageMetricCard(
                  label: 'Requests',
                  value: requests > 0 ? requests.toString() : '—',
                  icon: Icons.bolt_rounded,
                ),
                _ProviderUsageMetricCard(
                  label: 'Providers',
                  value: hasUsage ? providersWithUsage.toString() : '—',
                  icon: Icons.hub_rounded,
                ),
              ];
              if (compact) {
                return Wrap(
                  spacing: 8,
                  runSpacing: 8,
                  children: cards,
                );
              }
              return Row(
                children: [
                  for (var i = 0; i < cards.length; i++) ...[
                    Expanded(child: cards[i]),
                    if (i != cards.length - 1) const SizedBox(width: 8),
                  ],
                ],
              );
            },
          ),
          if (latestUpdatedAt.isNotEmpty) ...[
            const SizedBox(height: 8),
            Text(
              'Updated $latestUpdatedAt',
              textAlign: TextAlign.right,
              style: TextStyle(color: context.tcPalette.muted, fontSize: 10),
            ),
          ],
        ],
      ),
    );
  }

  // MARK: - Agent Role Row

  Widget _buildAgentRoleRow(
    _AgentRoleDraft draft, {
    required bool disabled,
    required bool showDivider,
  }) {
    final options = _agentRoleOptionsFor(draft);
    final byId = {for (final option in options) option.id: option};
    final configured = draft.modelEntryIds.isNotEmpty;
    final primary = configured ? byId[draft.modelEntryIds.first] : null;
    final recommended = configured ? null : _recommendedAgentBrainOption(draft);

    Widget primarySection() => Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            _agentBrainsPanel(
              padding: 12,
              child: _buildAgentPrimarySelector(
                draft,
                options: options,
                primary: primary,
                disabled: disabled,
              ),
            ),
            if (recommended != null) ...[
              const SizedBox(height: 10),
              _AgentBrainSuggestion(
                label: recommended.label,
                onTap: disabled
                    ? null
                    : () => _setRolePrimaryModel(
                          draft.role,
                          recommended.id,
                        ),
              ),
            ],
          ],
        );

    Widget fallbackSection() => _agentBrainsPanel(
          padding: 14,
          child: _buildAgentFallbackPriorityList(
            draft,
            byId,
            options: options,
            disabled: disabled,
          ),
        );

    return DecoratedBox(
      decoration: BoxDecoration(
        border: showDivider
            ? Border(
                bottom: BorderSide(
                  color: context.tcPalette.line.withValues(alpha: 0.25),
                ),
              )
            : null,
      ),
      child: LayoutBuilder(
        builder: (context, outerConstraints) {
          final phone = outerConstraints.maxWidth < 560;
          return Padding(
            padding: EdgeInsets.symmetric(
              vertical: phone ? 7 : 10,
              horizontal: phone ? 6 : 10,
            ),
            child: LayoutBuilder(
              builder: (context, constraints) {
                final twoColumn = constraints.maxWidth >= 820;
                final cardHeader = _agentBrainsPanel(
                  padding: 14,
                  child: _buildAgentRoleHeader(draft, configured: configured),
                );
                if (!twoColumn) {
                  return Column(
                    crossAxisAlignment: CrossAxisAlignment.stretch,
                    children: [
                      cardHeader,
                      const SizedBox(height: 10),
                      primarySection(),
                      const SizedBox(height: 10),
                      fallbackSection(),
                    ],
                  );
                }
                return Row(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    SizedBox(width: 240, child: cardHeader),
                    const SizedBox(width: 18),
                    Expanded(flex: 5, child: primarySection()),
                    const SizedBox(width: 18),
                    Expanded(flex: 6, child: fallbackSection()),
                  ],
                );
              },
            ),
          );
        },
      ),
    );
  }

  Widget _buildAgentRoleHeader(
    _AgentRoleDraft draft, {
    required bool configured,
  }) {
    return Row(
      children: [
        Container(
          width: 32,
          height: 32,
          decoration: BoxDecoration(
            color: configured
                ? context.tcPalette.selectedFill.withValues(alpha: 0.70)
                : context.tcPalette.softGrey.withValues(alpha: 0.35),
            borderRadius: BorderRadius.circular(8),
            border: Border.all(
              color: configured
                  ? context.tcPalette.selectedBorder.withValues(alpha: 0.35)
                  : context.tcPalette.line.withValues(alpha: 0.15),
            ),
          ),
          child: Icon(
            _roleIcon(draft),
            size: 16,
            color: configured
                ? context.tcPalette.rightPanelTabSelectedForeground
                : context.tcPalette.muted,
          ),
        ),
        const SizedBox(width: 12),
        Expanded(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Row(
                children: [
                  Flexible(
                    child: Text(
                      draft.label,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: TextStyle(
                        color: context.tcPalette.text,
                        fontSize: 14,
                        fontWeight: FontWeight.w600,
                        letterSpacing: -0.15,
                        fontFeatures: const [FontFeature.enable('calt')],
                      ),
                    ),
                  ),
                  const SizedBox(width: 8),
                  _AgentBrainCountBadge(count: draft.modelEntryIds.length),
                ],
              ),
              const SizedBox(height: 3),
              Text(
                _roleHint(draft),
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
                style: TextStyle(
                  color: configured
                      ? context.tcPalette.muted
                      : context.tcPalette.muted.withValues(alpha: 0.65),
                  fontSize: 11.5,
                  height: 1.3,
                  fontFeatures: const [FontFeature.enable('calt')],
                ),
              ),
            ],
          ),
        ),
      ],
    );
  }

  Widget _buildAgentPrimarySelector(
    _AgentRoleDraft draft, {
    required List<_AgentRoleModelOption> options,
    required _AgentRoleModelOption? primary,
    required bool disabled,
  }) {
    final enabled = !disabled && options.any((option) => !option.missing);
    return PopupMenuButton<String>(
      enabled: enabled,
      tooltip: enabled ? 'Choose primary model' : 'No model available',
      color: context.tcPalette.surface,
      position: PopupMenuPosition.under,
      onSelected: (modelId) => _setRolePrimaryModel(draft.role, modelId),
      itemBuilder: (context) => [
        for (final option in options)
          PopupMenuItem<String>(
            value: option.id,
            enabled: !disabled && !option.missing,
            child: _AgentBrainModelMenuItem(
              option: option,
              selected: primary?.id == option.id,
              badge: _modelSupportsRole(option.id, draft.role)
                  ? 'fit'
                  : option.enabled
                      ? ''
                      : option.disabledReason,
            ),
          ),
      ],
      child: Container(
        constraints: const BoxConstraints(minHeight: 46),
        padding: const EdgeInsets.fromLTRB(12, 10, 10, 10),
        decoration: BoxDecoration(
          color: context.tcPalette.softGrey
              .withValues(alpha: enabled ? 0.38 : 0.28),
          borderRadius: BorderRadius.circular(10),
          border: Border.all(
            color: primary == null
                ? context.tcPalette.line.withValues(alpha: 0.20)
                : context.tcPalette.selectedBorder.withValues(alpha: 0.25),
            width: 0.5,
          ),
        ),
        child: Row(
          children: [
            Container(
              width: 32,
              height: 32,
              decoration: BoxDecoration(
                color: primary != null
                    ? context.tcPalette.selectedFill.withValues(alpha: 0.15)
                    : context.tcPalette.softGrey.withValues(alpha: 0.25),
                shape: BoxShape.circle,
              ),
              child: Icon(
                primary == null
                    ? Icons.add_circle_outline_rounded
                    : Icons.auto_awesome_rounded,
                size: 18,
                color: primary == null
                    ? context.tcPalette.muted
                    : context.tcPalette.rightPanelTabSelectedForeground,
              ),
            ),
            const SizedBox(width: 10),
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                mainAxisAlignment: MainAxisAlignment.center,
                children: [
                  Text(
                    primary?.label ?? 'Choose primary model',
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: TextStyle(
                      color: primary == null
                          ? context.tcPalette.muted
                          : context.tcPalette.text,
                      fontSize: 13,
                      fontWeight: FontWeight.w500,
                      fontFeatures: const [FontFeature.enable('calt')],
                    ),
                  ),
                  const SizedBox(height: 2),
                  Text(
                    primary == null
                        ? 'Starts here when this agent is selected.'
                        : 'Primary model for this agent.',
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: TextStyle(
                      color: context.tcPalette.muted,
                      fontSize: 11,
                      height: 1.25,
                    ),
                  ),
                ],
              ),
            ),
            Icon(
              Icons.expand_more_rounded,
              color: context.tcPalette.muted,
              size: 17,
            ),
            if (primary != null) ...[
              if (!primary.enabled || primary.missing) ...[
                const SizedBox(width: 6),
                Container(
                  padding:
                      const EdgeInsets.symmetric(horizontal: 6, vertical: 2),
                  decoration: BoxDecoration(
                    color: primary.missing
                        ? context.tcPalette.red.withValues(alpha: 0.15)
                        : context.tcPalette.softGrey.withValues(alpha: 0.25),
                    borderRadius: BorderRadius.circular(4),
                  ),
                  child: Text(
                    primary.missing
                        ? 'missing'
                        : primary.disabledReason.isEmpty
                            ? 'off'
                            : primary.disabledReason,
                    style: TextStyle(
                      color: primary.missing
                          ? context.tcPalette.red
                          : context.tcPalette.muted,
                      fontSize: 9.5,
                      fontWeight: FontWeight.w500,
                    ),
                  ),
                ),
              ],
              const SizedBox(width: 6),
              _AgentBrainMiniIconButton(
                key: ValueKey(
                  'agent-role-remove-${draft.role}-${primary.id}',
                ),
                tooltip: 'Clear ${primary.label}',
                icon: Icons.close_rounded,
                onPressed: disabled
                    ? null
                    : () => _removeModelFromRole(draft.role, primary.id),
              ),
            ],
          ],
        ),
      ),
    );
  }

  Widget _buildAgentFallbackPriorityList(
    _AgentRoleDraft draft,
    Map<String, _AgentRoleModelOption> byId, {
    required List<_AgentRoleModelOption> options,
    required bool disabled,
  }) {
    final fallbackIds = draft.modelEntryIds.skip(1).toList();
    final availableFallbacks = options
        .where(
          (option) =>
              !option.missing && !draft.modelEntryIds.contains(option.id),
        )
        .toList();
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Row(
          children: [
            Container(
              width: 28,
              height: 28,
              decoration: BoxDecoration(
                color: context.tcPalette.line.withValues(alpha: 0.10),
                shape: BoxShape.circle,
              ),
              child: Icon(
                Icons.low_priority_rounded,
                size: 16,
                color: context.tcPalette.muted,
              ),
            ),
            const SizedBox(width: 8),
            Text(
              'Fallbacks',
              style: TextStyle(
                color: context.tcPalette.muted,
                fontSize: 12,
                fontWeight: FontWeight.w600,
                letterSpacing: -0.1,
              ),
            ),
            const SizedBox(width: 6),
            Expanded(
              child: Text(
                fallbackIds.isEmpty
                    ? 'optional backup models'
                    : 'used in order if needed',
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
                style: TextStyle(color: context.tcPalette.muted, fontSize: 10),
              ),
            ),
            _AgentBrainAddFallbackButton(
              key: ValueKey('agent-role-add-${draft.role}'),
              options: availableFallbacks,
              disabled: disabled || availableFallbacks.isEmpty,
              onSelected: (modelId) =>
                  _addRoleFallbackModel(draft.role, modelId),
            ),
          ],
        ),
        const SizedBox(height: 6),
        if (fallbackIds.isEmpty)
          const _AgentBrainPlaceholder()
        else
          Wrap(
            spacing: 6,
            runSpacing: 6,
            children: [
              for (var index = 1; index < draft.modelEntryIds.length; index++)
                _buildAgentRoleModelChip(
                  draft,
                  index,
                  byId[draft.modelEntryIds[index]] ??
                      _AgentRoleModelOption(
                        id: draft.modelEntryIds[index],
                        label: 'Missing model: ${draft.modelEntryIds[index]}',
                        enabled: false,
                        missing: true,
                      ),
                  disabled: disabled,
                  canMoveUp: index > 0,
                  canMoveDown: index < draft.modelEntryIds.length - 1,
                ),
            ],
          ),
      ],
    );
  }

  Widget _buildAgentRoleModelChip(
    _AgentRoleDraft draft,
    int index,
    _AgentRoleModelOption option, {
    required bool disabled,
    required bool canMoveUp,
    required bool canMoveDown,
  }) {
    final textColor = option.missing
        ? tcRed
        : option.enabled
            ? context.tcPalette.text
            : context.tcPalette.muted;
    return LayoutBuilder(
      builder: (context, constraints) {
        final maxChipWidth = constraints.hasBoundedWidth
            ? math.min(220.0, constraints.maxWidth)
            : 220.0;
        return Container(
          constraints: BoxConstraints(maxWidth: maxChipWidth),
          padding: const EdgeInsets.fromLTRB(6, 2, 1, 2),
          decoration: BoxDecoration(
            color: option.missing
                ? tcRed.withValues(alpha: 0.10)
                : context.tcPalette.softGrey.withValues(alpha: 0.42),
            borderRadius: BorderRadius.circular(7),
            border: Border.all(
              color: context.tcPalette.line.withValues(alpha: 0.24),
            ),
          ),
          child: Row(
            mainAxisSize: MainAxisSize.min,
            children: [
              Container(
                width: 14,
                height: 14,
                decoration: BoxDecoration(
                  color: context.tcPalette.elevatedPanel,
                  shape: BoxShape.circle,
                ),
                child: Center(
                  child: Text(
                    '${index + 1}',
                    style:
                        TextStyle(color: context.tcPalette.muted, fontSize: 9),
                  ),
                ),
              ),
              const SizedBox(width: 4),
              Flexible(
                child: Text(
                  option.label,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(color: textColor, fontSize: 10),
                ),
              ),
              if (!option.enabled && !option.missing) ...[
                const SizedBox(width: 4),
                Flexible(
                  child: Text(
                    option.disabledReason.isEmpty
                        ? 'off'
                        : option.disabledReason,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style:
                        TextStyle(color: context.tcPalette.muted, fontSize: 9),
                  ),
                ),
              ],
              _AgentBrainMiniIconButton(
                key: ValueKey('agent-role-move-up-${draft.role}-${option.id}'),
                tooltip: 'Move ${option.label} up',
                icon: Icons.keyboard_arrow_up_rounded,
                onPressed: disabled || !canMoveUp
                    ? null
                    : () => _moveRoleModel(draft.role, index, index - 1),
              ),
              _AgentBrainMiniIconButton(
                key:
                    ValueKey('agent-role-move-down-${draft.role}-${option.id}'),
                tooltip: 'Move ${option.label} down',
                icon: Icons.keyboard_arrow_down_rounded,
                onPressed: disabled || !canMoveDown
                    ? null
                    : () => _moveRoleModel(draft.role, index, index + 1),
              ),
              _AgentBrainMiniIconButton(
                key: ValueKey('agent-role-remove-${draft.role}-${option.id}'),
                tooltip: 'Remove ${option.label}',
                icon: Icons.close_rounded,
                onPressed: disabled
                    ? null
                    : () => _removeModelFromRole(draft.role, option.id),
              ),
            ],
          ),
        );
      },
    );
  }
}
