// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of '../../tastecode_ui.dart';

extension _ProviderSettingsLayout on _ProviderSettingsPanelState {
  Widget _buildBrainTopBar() {
    final configuredBrains =
        _roleDrafts.where((draft) => draft.modelEntryIds.isNotEmpty).length;
    final enabledProviders =
        _providers.where((provider) => provider.enabled).length;
    final enabledModels = _models.where((model) => model.enabled).length;
    return Container(
      constraints: const BoxConstraints(minHeight: 64),
      padding: const EdgeInsets.fromLTRB(14, 10, 14, 10),
      decoration: BoxDecoration(
        color: context.tcPalette.conversationBackground.withValues(alpha: 0.82),
        border: Border(
          bottom: BorderSide(
            color: context.tcPalette.line.withValues(alpha: 0.50),
          ),
        ),
      ),
      child: LayoutBuilder(
        builder: (context, constraints) {
          final compact = constraints.maxWidth < 820;
          final title = Row(
            mainAxisSize: MainAxisSize.min,
            children: [
              Container(
                width: 34,
                height: 34,
                decoration: BoxDecoration(
                  gradient: LinearGradient(
                    begin: Alignment.topLeft,
                    end: Alignment.bottomRight,
                    colors: [
                      context.tcPalette.selectedFill.withValues(alpha: 0.95),
                      context.tcPalette.softGrey.withValues(alpha: 0.52),
                    ],
                  ),
                  borderRadius: BorderRadius.circular(10),
                  border: Border.all(
                    color: context.tcPalette.selectedBorder
                        .withValues(alpha: 0.38),
                  ),
                ),
                child: Icon(
                  Icons.psychology_alt_rounded,
                  size: 19,
                  color: context.tcPalette.text,
                ),
              ),
              const SizedBox(width: 10),
              Flexible(
                child: Column(
                  mainAxisSize: MainAxisSize.min,
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      'Brain Provider',
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: TextStyle(
                        color: context.tcPalette.text,
                        fontSize: 15,
                        fontWeight: FontWeight.w700,
                        letterSpacing: -0.25,
                        fontFeatures: const [FontFeature.enable('calt')],
                      ),
                    ),
                    if (!compact) ...[
                      const SizedBox(height: 2),
                      Text(
                        'Connect model providers, tune display mode, and route agent brains.',
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: TextStyle(
                          color: context.tcPalette.muted,
                          fontSize: 11.5,
                          height: 1.2,
                        ),
                      ),
                    ],
                  ],
                ),
              ),
            ],
          );
          final tabs = Container(
            padding: const EdgeInsets.all(3),
            decoration: BoxDecoration(
              color: context.tcPalette.softGrey.withValues(alpha: 0.36),
              borderRadius: BorderRadius.circular(10),
              border: Border.all(
                color: context.tcPalette.line.withValues(alpha: 0.36),
              ),
            ),
            child: Row(
              mainAxisSize: MainAxisSize.min,
              children: [
                _BrainTabButton(
                  key: const ValueKey('brain-tab-provider'),
                  label: compact ? 'Providers' : 'Provider setup',
                  selected: _selectedBrainTab == 'provider',
                  onTap: () {
                    _setProviderState(() {
                      _selectedBrainTab = 'provider';
                    });
                  },
                ),
                if (widget.showAgentBrainSettings) ...[
                  const SizedBox(width: 3),
                  _BrainTabButton(
                    key: const ValueKey('brain-tab-agent-brains'),
                    label: 'Agent Brains',
                    selected: _selectedBrainTab == 'agent_brains',
                    onTap: () {
                      _setProviderState(() {
                        _selectedBrainTab = 'agent_brains';
                      });
                    },
                  ),
                ],
              ],
            ),
          );
          final metrics = Wrap(
            spacing: 6,
            runSpacing: 6,
            alignment: WrapAlignment.end,
            children: [
              _AgentBrainSummaryPill(
                label: '$enabledProviders providers',
                icon: Icons.hub_rounded,
              ),
              _AgentBrainSummaryPill(
                label: '$enabledModels models',
                icon: Icons.memory_rounded,
              ),
              if (widget.showAgentBrainSettings)
                _AgentBrainSummaryPill(
                  label: '$configuredBrains/${_roleDrafts.length} brains',
                  icon: Icons.psychology_alt_rounded,
                ),
            ],
          );
          if (compact) {
            final phone = constraints.maxWidth < 560;
            return Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                title,
                const SizedBox(height: 10),
                if (phone) ...[
                  SingleChildScrollView(
                    scrollDirection: Axis.horizontal,
                    child: tabs,
                  ),
                  const SizedBox(height: 8),
                  Align(alignment: Alignment.centerLeft, child: metrics),
                ] else
                  Row(
                    children: [
                      tabs,
                      const SizedBox(width: 8),
                      Expanded(
                        child: Align(
                          alignment: Alignment.centerRight,
                          child: metrics,
                        ),
                      ),
                    ],
                  ),
              ],
            );
          }
          return Row(
            children: [
              Expanded(flex: 3, child: title),
              const SizedBox(width: 12),
              tabs,
              const SizedBox(width: 12),
              Expanded(
                  flex: 2,
                  child:
                      Align(alignment: Alignment.centerRight, child: metrics)),
            ],
          );
        },
      ),
    );
  }

  Widget _buildProviderToolbar() {
    return Container(
      height: 52,
      padding: const EdgeInsets.symmetric(horizontal: 14),
      decoration: BoxDecoration(
        border: Border(
          bottom: BorderSide(color: context.tcPalette.line),
        ),
      ),
      child: Row(
        children: [
          Expanded(
            child: TextField(
              controller: _providerSearchController,
              style: TextStyle(color: context.tcPalette.text, fontSize: 13),
              cursorColor: context.tcPalette.text,
              decoration: InputDecoration(
                isDense: true,
                border: InputBorder.none,
                prefixIcon: Icon(Icons.search,
                    size: 17, color: context.tcPalette.muted),
                prefixIconConstraints: const BoxConstraints(
                  minWidth: 30,
                  minHeight: 30,
                ),
                hintText: 'Search Providers...',
                hintStyle:
                    TextStyle(color: context.tcPalette.muted, fontSize: 13),
              ),
              onChanged: (_) => _setProviderState(() {}),
            ),
          ),
          _ProviderIconButton(
            tooltip: widget.canEditProviders
                ? 'Add provider'
                : 'No permission to add providers',
            icon: Icons.add,
            onPressed:
                (widget.disabled || !widget.canEditProviders || widget.saving)
                    ? null
                    : _showAddProviderDialog,
          ),
        ],
      ),
    );
  }

  Widget _buildProviderList(
    List<_ProviderDraft> enabled,
    List<_ProviderDraft> disabled,
  ) {
    return ListView(
      padding: const EdgeInsets.fromLTRB(10, 12, 10, 14),
      children: [
        const _ProviderAllRow(),
        const SizedBox(height: 12),
        if (enabled.isNotEmpty) ...[
          const _ProviderGroupHeader(label: 'Enabled'),
          for (final provider in enabled) _providerListTile(provider),
        ],
        if (disabled.isNotEmpty) ...[
          const _ProviderGroupHeader(label: 'Disabled'),
          for (final provider in disabled) _providerListTile(provider),
        ],
        if (enabled.isEmpty && disabled.isEmpty)
          Padding(
            padding: const EdgeInsets.all(12),
            child: Text(
              'No providers match the search.',
              style: TextStyle(color: context.tcPalette.muted, fontSize: 12),
            ),
          ),
      ],
    );
  }

  Widget _providerListTile(_ProviderDraft provider) {
    final selected = provider.id == _selectedProviderId;
    return Padding(
      padding: const EdgeInsets.symmetric(vertical: 3),
      child: InkWell(
        key: ValueKey('provider-manager-provider-${provider.id}'),
        borderRadius: BorderRadius.circular(8),
        onTap: () => _selectProvider(provider.id),
        child: AnimatedContainer(
          duration: const Duration(milliseconds: 140),
          constraints: const BoxConstraints(minHeight: 40),
          padding: const EdgeInsets.symmetric(horizontal: 9, vertical: 6),
          decoration: BoxDecoration(
            color:
                selected ? context.tcPalette.selectedFill : Colors.transparent,
            borderRadius: BorderRadius.circular(8),
          ),
          child: Row(
            children: [
              _ProviderAvatar(provider: provider),
              const SizedBox(width: 10),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      provider.label,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: TextStyle(
                        color: selected
                            ? context.tcPalette.text
                            : context.tcPalette.muted,
                        fontSize: 13,
                        fontWeight:
                            selected ? tcAppFontWeight : FontWeight.w400,
                      ),
                    ),
                  ],
                ),
              ),
              const SizedBox(width: 6),
              _ProviderCompactSwitch(
                value: provider.enabled,
                onChanged: (widget.disabled ||
                        !widget.canEditProviders ||
                        widget.saving)
                    ? null
                    : (value) {
                        _setProviderState(() {
                          provider.enabled = value;
                          if (provider.id == _selectedProviderId) {
                            _selectedEnabled = value;
                          }
                          provider.configured = true;
                          _dirty = true;
                        });
                      },
              ),
            ],
          ),
        ),
      ),
    );
  }

  Widget _buildAgentBrainsWorkspace({required bool compact}) {
    return Container(
      color: Colors.transparent,
      child: Column(
        children: [
          Expanded(
            child: ListView(
              key: const ValueKey('agent-brains-config-scroll'),
              padding: EdgeInsets.fromLTRB(
                compact ? 4 : 8,
                compact ? 4 : 8,
                compact ? 4 : 8,
                compact ? 8 : 10,
              ),
              children: [
                _buildAgentBrainsSection(),
              ],
            ),
          ),
          _buildSaveFooter(statusText: 'Unsaved brain changes'),
        ],
      ),
    );
  }

  Widget _buildProviderDetail(_ProviderDraft? provider) {
    if (provider == null) {
      return Center(
        child: Text(
          'Select a provider',
          style: TextStyle(color: context.tcPalette.muted, fontSize: 13),
        ),
      );
    }
    final models = _filteredModels(provider.id);
    final providerSecret = _providerSecretLabel(provider);
    return Container(
      color: context.tcPalette.appBackground,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Padding(
            padding: const EdgeInsets.fromLTRB(22, 16, 10, 13),
            child: Row(
              children: [
                Text(
                  provider.label.toUpperCase(),
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(
                    color: context.tcPalette.text,
                    fontSize: 14,
                    fontWeight: tcAppFontWeight,
                    letterSpacing: 0,
                  ),
                ),
                const SizedBox(width: 12),
                _ProviderAvatar(provider: provider, large: true),
                const SizedBox(width: 6),
                Flexible(
                  child: Text(
                    _providerDisplayFamily(provider),
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: TextStyle(
                      color: context.tcPalette.text,
                      fontSize: 14,
                      fontWeight: tcAppFontWeight,
                    ),
                  ),
                ),
                const SizedBox(width: 8),
                const _ProviderHelpDot(),
                const Spacer(),
                _ProviderActionButton(
                  tooltip: _defaultProviderTemplateIds.contains(provider.id)
                      ? 'Built-in providers cannot be removed'
                      : (widget.canEditProviders
                          ? 'Remove provider'
                          : 'No permission to remove providers'),
                  icon: Icons.delete_outline_rounded,
                  label: 'Remove',
                  onPressed: (widget.disabled ||
                          !widget.canEditProviders ||
                          widget.saving ||
                          _defaultProviderTemplateIds.contains(provider.id))
                      ? null
                      : () => unawaited(_showRemoveProviderDialog(provider)),
                ),
              ],
            ),
          ),
          Divider(height: 1, color: context.tcPalette.line),
          Expanded(
            child: ListView(
              key: const ValueKey('provider-manager-model-list-scroll'),
              padding: const EdgeInsets.fromLTRB(22, 20, 22, 22),
              children: [
                _buildProviderForm(provider, providerSecret, models),
                const SizedBox(height: 18),
                // Wrap in a ListenableBuilder so usage polls rebuild only this
                // card, not the whole provider detail view. Falls back to a
                // direct build when no probe is wired (e.g. tests).
                widget.probe != null
                    ? ListenableBuilder(
                        listenable: widget.probe!,
                        builder: (context, _) =>
                            _buildProviderUsageDashboard(provider, models),
                      )
                    : _buildProviderUsageDashboard(provider, models),
                const SizedBox(height: 26),
                _buildModelHeader(models.length),
                const SizedBox(height: 10),
                _buildModelTabs(models.length),
                const SizedBox(height: 10),
                if (models.isEmpty)
                  Padding(
                    padding: const EdgeInsets.symmetric(vertical: 12),
                    child: Center(
                      child: Text(
                        'No models configured for this provider.',
                        style: TextStyle(
                            color: context.tcPalette.muted, fontSize: 12),
                      ),
                    ),
                  )
                else
                  ..._buildModelGroups(models),
              ],
            ),
          ),
          _buildSaveFooter(),
        ],
      ),
    );
  }

  Widget _buildProviderForm(
    _ProviderDraft provider,
    String providerSecret,
    List<_ProviderModelDraft> models,
  ) {
    final connectivityModels = models.isEmpty
        ? _defaultModelTemplates(provider.id)
        : models.map((model) => model.model).toList();
    final selectedConnectivityModel = connectivityModels.isEmpty
        ? ''
        : connectivityModels.contains(_modelSearchController.text.trim())
            ? _modelSearchController.text.trim()
            : connectivityModels.first;
    return Column(
      children: [
        _providerConfigRow(
          title: 'API Key',
          subtitle:
              'Paste a provider key to use for model fetch and save it as the provider secret',
          control: _providerDarkTextField(
            _apiKeyController,
            hintText: provider.secretConfigured
                ? 'Saved secret configured — paste to replace'
                : 'sk-…',
            helper: providerSecret,
            obscureText: true,
            showVisibilityIcon: true,
          ),
        ),
        const SizedBox(height: 16),
        _providerConfigRow(
          title: 'API Proxy URL',
          subtitle: 'Must include http(s)://',
          control: _providerDarkTextField(
            _baseUrlController,
            hintText: provider.baseUrl.isEmpty
                ? 'https://api.${provider.id}.com'
                : provider.baseUrl,
          ),
        ),
        const SizedBox(height: 16),
        _providerConfigRow(
          title: 'Conversation Display',
          subtitle: 'Choose how streamed Responses events are grouped',
          control: _ProviderSegmentedControl(
            values: _providerConversationDisplayOptions,
            selected: _selectedConversationDisplay,
            labelFor: _providerConversationDisplayLabel,
            onSelected:
                (widget.disabled || !widget.canEditProviders || widget.saving)
                    ? null
                    : (value) {
                        _setProviderState(() {
                          _selectedConversationDisplay =
                              _normalizeProviderConversationDisplay(value);
                          _applySelectedFieldChanges();
                          _dirty = true;
                        });
                      },
          ),
        ),
        const SizedBox(height: 16),
        _providerConfigRow(
          title: 'Connectivity Check',
          subtitle: 'Test if the API Key and proxy URL are correctly filled',
          control: Row(
            children: [
              Expanded(
                child: Container(
                  height: 28,
                  padding: const EdgeInsets.symmetric(horizontal: 10),
                  decoration: BoxDecoration(
                    color: context.tcPalette.softGrey,
                    borderRadius: BorderRadius.circular(7),
                  ),
                  child: DropdownButtonHideUnderline(
                    child: DropdownButton<String>(
                      dropdownColor: context.tcPalette.surface,
                      isExpanded: true,
                      value: selectedConnectivityModel.isEmpty
                          ? null
                          : selectedConnectivityModel,
                      hint: Text(
                        'Select model',
                        style: TextStyle(color: context.tcPalette.muted),
                      ),
                      icon: Icon(Icons.expand_more,
                          color: context.tcPalette.muted, size: 14),
                      style: TextStyle(
                          color: context.tcPalette.text, fontSize: 12),
                      items: connectivityModels
                          .map((model) => DropdownMenuItem(
                                value: model,
                                child: Text(
                                  model,
                                  overflow: TextOverflow.ellipsis,
                                ),
                              ))
                          .toList(),
                      onChanged: null,
                    ),
                  ),
                ),
              ),
              const SizedBox(width: 8),
              SizedBox(
                height: 28,
                child: FilledButton(
                  onPressed: null,
                  style: FilledButton.styleFrom(
                    disabledBackgroundColor: context.tcPalette.softGrey,
                    disabledForegroundColor:
                        context.tcPalette.text.withValues(alpha: 0.85),
                    shape: RoundedRectangleBorder(
                      borderRadius: BorderRadius.circular(7),
                    ),
                    padding: const EdgeInsets.symmetric(horizontal: 14),
                    minimumSize: Size.zero,
                    tapTargetSize: MaterialTapTargetSize.shrinkWrap,
                    visualDensity: VisualDensity.compact,
                    textStyle: const TextStyle(
                      fontSize: 11,
                      fontWeight: tcAppFontWeight,
                    ),
                  ),
                  child: const Text('Check'),
                ),
              ),
            ],
          ),
        ),
        const SizedBox(height: 18),
        Center(
          child: Wrap(
            spacing: 6,
            alignment: WrapAlignment.center,
            crossAxisAlignment: WrapCrossAlignment.center,
            children: [
              Icon(Icons.lock_outline,
                  size: 13, color: context.tcPalette.muted),
              Text(
                'Your key and proxy URL will be encrypted using',
                style: TextStyle(color: context.tcPalette.muted, fontSize: 11),
              ),
              const Text(
                'AES-GCM',
                style: TextStyle(color: Color(0xff58b7d9), fontSize: 11),
              ),
              Text(
                'encryption algorithm',
                style: TextStyle(color: context.tcPalette.muted, fontSize: 11),
              ),
            ],
          ),
        ),
      ],
    );
  }

  Widget _buildProviderUsageDashboard(
    _ProviderDraft provider,
    List<_ProviderModelDraft> models,
  ) {
    final usage = provider.usage;
    final enabledModelCount = models.where((model) => model.enabled).length;
    final title = usage.hasReportedUsage || usage.hasLifetimeUsage
        ? 'Provider token usage'
        : 'Provider token usage ready';
    final subtitle = usage.hasLifetimeUsage
        ? 'All-time usage is stored locally on this app; latest runtime counters update while you use providers.'
        : usage.hasReportedUsage
            ? 'Latest usage reported by the runtime${usage.window.trim().isEmpty ? '' : ' · ${usage.window.trim()}'}'
            : 'Run a turn with this provider to populate token usage in the dashboard.';
    return Container(
      padding: const EdgeInsets.all(14),
      decoration: BoxDecoration(
        color: context.tcPalette.surface.withValues(alpha: 0.72),
        borderRadius: BorderRadius.circular(12),
        border: Border.all(
          color: context.tcPalette.line.withValues(alpha: 0.55),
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
                  color:
                      _providerBrandColor(provider.id).withValues(alpha: 0.16),
                  borderRadius: BorderRadius.circular(9),
                ),
                child: Icon(
                  Icons.query_stats_rounded,
                  size: 17,
                  color: _providerBrandColor(provider.id),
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
                  label: 'All-time tokens',
                  value: _formatProviderTokenCount(
                    usage.displayLifetimeTotalTokens,
                  ),
                  icon: Icons.history_rounded,
                ),
                _ProviderUsageMetricCard(
                  label: 'Latest tokens',
                  value: _formatProviderTokenCount(usage.displayTotalTokens),
                  icon: Icons.token_rounded,
                ),
                _ProviderUsageMetricCard(
                  label: 'All-time input',
                  value: _formatProviderTokenCount(usage.lifetimeInputTokens),
                  icon: Icons.call_received_rounded,
                ),
                _ProviderUsageMetricCard(
                  label: 'All-time output',
                  value: _formatProviderTokenCount(usage.lifetimeOutputTokens),
                  icon: Icons.call_made_rounded,
                ),
                _ProviderUsageMetricCard(
                  label: 'All-time requests',
                  value: usage.lifetimeRequests > 0
                      ? usage.lifetimeRequests.toString()
                      : '0',
                  icon: Icons.bolt_rounded,
                ),
                _ProviderUsageMetricCard(
                  label: 'Active models',
                  value: enabledModelCount.toString(),
                  icon: Icons.memory_rounded,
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
          if (usage.updatedAt.trim().isNotEmpty) ...[
            const SizedBox(height: 8),
            Text(
              'Updated ${usage.updatedAt.trim()}',
              textAlign: TextAlign.right,
              style: TextStyle(color: context.tcPalette.muted, fontSize: 10),
            ),
          ],
        ],
      ),
    );
  }

  Widget _providerConfigRow({
    required String title,
    required String subtitle,
    required Widget control,
  }) {
    return LayoutBuilder(
      builder: (context, constraints) {
        final compact = constraints.maxWidth < 720;
        final label = Column(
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
            const SizedBox(height: 3),
            Text(
              subtitle,
              style: TextStyle(
                color: context.tcPalette.muted,
                fontSize: 11,
                height: 1.2,
              ),
            ),
          ],
        );
        if (compact) {
          return Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              label,
              const SizedBox(height: 8),
              control,
            ],
          );
        }
        return Row(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            SizedBox(width: 280, child: label),
            Expanded(
              child: Align(
                alignment: Alignment.centerRight,
                child: ConstrainedBox(
                  constraints: const BoxConstraints(maxWidth: 390),
                  child: control,
                ),
              ),
            ),
          ],
        );
      },
    );
  }

  Widget _providerDarkTextField(
    TextEditingController controller, {
    required String hintText,
    String helper = '',
    bool obscureText = false,
    bool showVisibilityIcon = false,
  }) {
    return TextField(
      controller: controller,
      enabled: !widget.disabled && widget.canEditProviders && !widget.saving,
      obscureText: obscureText,
      enableSuggestions: !obscureText,
      autocorrect: !obscureText,
      style: TextStyle(color: context.tcPalette.text, fontSize: 13),
      cursorColor: context.tcPalette.text,
      decoration: InputDecoration(
        isDense: true,
        filled: true,
        fillColor: context.tcPalette.softGrey,
        hintText: hintText,
        hintStyle: TextStyle(color: context.tcPalette.muted),
        helperText: helper.trim().isEmpty ? null : helper,
        helperMaxLines: 2,
        helperStyle: TextStyle(color: context.tcPalette.muted, fontSize: 10),
        suffixIcon: showVisibilityIcon
            ? Icon(Icons.visibility_off_outlined,
                size: 14, color: context.tcPalette.muted)
            : null,
        suffixIconConstraints: showVisibilityIcon
            ? const BoxConstraints(minWidth: 32, minHeight: 32)
            : null,
        contentPadding: const EdgeInsets.symmetric(horizontal: 12, vertical: 9),
        border: OutlineInputBorder(
          borderRadius: BorderRadius.circular(8),
          borderSide: BorderSide.none,
        ),
        enabledBorder: OutlineInputBorder(
          borderRadius: BorderRadius.circular(8),
          borderSide: BorderSide.none,
        ),
        focusedBorder: OutlineInputBorder(
          borderRadius: BorderRadius.circular(8),
          borderSide: BorderSide(color: context.tcPalette.selectedBorder),
        ),
      ),
      onChanged: (_) {
        _applySelectedFieldChanges();
        _markDirty();
      },
    );
  }
}
