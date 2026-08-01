// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of '../../tastecode_ui.dart';

extension _ProviderSettingsState on _ProviderSettingsPanelState {
  void _reloadDrafts({required bool selectPreferred}) {
    final parsed = _providerDraftsFromSettings(widget.settings, widget.secrets);
    _providers = parsed.providers;
    _models = parsed.models;
    _roleDrafts = _agentRoleDraftsFromRouting(
      widget.settings.agentModelRouting,
      models: _models,
    );
    _overlayProviderUsage();
    if (selectPreferred || _selectedProviderId.isEmpty) {
      _selectedProviderId = _providers
          .firstWhere(
            (provider) => provider.enabled,
            orElse: () => _providers.first,
          )
          .id;
    } else if (!_providers
        .any((provider) => provider.id == _selectedProviderId)) {
      _selectedProviderId = _providers.first.id;
    }
    _loadSelectedProviderIntoFields();
    _dirty = false;
    _localError = null;
  }

  /// Overlays the latest aggregated token usage from [widget.probe] onto each
  /// provider draft. Called whenever drafts are rebuilt and whenever the probe
  /// notifies (see [_handleProviderUsageChanged]). When the probe has no data
  /// for a provider the draft keeps its existing usage (typically the empty
  /// default), so the dashboard renders its "ready" placeholder.
  void _overlayProviderUsage() {
    final probe = widget.probe;
    if (probe == null) return;
    for (final provider in _providers) {
      final usage = probe.usageFor(provider.id, type: provider.type);
      final lifetimeUsage =
          probe.lifetimeUsageFor(provider.id, type: provider.type);
      if (usage != null || lifetimeUsage != null) {
        provider.usage = _ProviderUsageDraft(
          inputTokens: usage?.inputTokens ?? provider.usage.inputTokens,
          outputTokens: usage?.outputTokens ?? provider.usage.outputTokens,
          totalTokens: usage?.totalTokens ?? provider.usage.totalTokens,
          requests: usage?.requests ?? provider.usage.requests,
          costMicros: usage?.costMicros ?? provider.usage.costMicros,
          lifetimeInputTokens:
              lifetimeUsage?.inputTokens ?? provider.usage.lifetimeInputTokens,
          lifetimeOutputTokens: lifetimeUsage?.outputTokens ??
              provider.usage.lifetimeOutputTokens,
          lifetimeTotalTokens: lifetimeUsage?.displayTotalTokens ??
              provider.usage.lifetimeTotalTokens,
          lifetimeRequests:
              lifetimeUsage?.requests ?? provider.usage.lifetimeRequests,
          lifetimeCostMicros:
              lifetimeUsage?.costMicros ?? provider.usage.lifetimeCostMicros,
          window: '',
          updatedAt: usage?.updatedAt ??
              lifetimeUsage?.updatedAt ??
              provider.usage.updatedAt,
        );
      }
    }
  }

  /// Re-applies the usage overlay and rebuilds the dashboard when the probe
  /// emits a new snapshot. Attached in initState, detached in dispose.
  void _handleProviderUsageChanged() {
    _overlayProviderUsage();
    _setProviderState(() {});
  }

  _ProviderDraft? get _selectedProvider {
    for (final provider in _providers) {
      if (provider.id == _selectedProviderId) {
        return provider;
      }
    }
    return _providers.isEmpty ? null : _providers.first;
  }

  void _loadSelectedProviderIntoFields() {
    final provider = _selectedProvider;
    if (provider == null) {
      return;
    }
    _loadingSelectedProviderFields = true;
    try {
      _labelController.text = provider.label;
      _baseUrlController.text = provider.baseUrl;
      _apiKeyController.clear();
      _priorityController.text =
          provider.priority == 0 ? '' : provider.priority.toString();
      _selectedType =
          provider.type.isEmpty ? 'openai-compatible' : provider.type;
      _selectedAuth = provider.auth.isEmpty ? 'api_key' : provider.auth;
      _selectedOpenAIAPI = provider.openAIAPI.trim();
      _selectedToolCallParser = provider.toolCallParser.trim();
      _selectedConversationDisplay =
          _normalizeProviderConversationDisplay(provider.conversationDisplay);
      _selectedEnabled = provider.enabled;
      _selectedLocal = provider.local;
    } finally {
      _loadingSelectedProviderFields = false;
    }
  }

  void _selectProvider(String providerId) {
    if (providerId == _selectedProviderId) {
      return;
    }
    _setProviderState(() {
      _selectedProviderId = providerId;
      _loadSelectedProviderIntoFields();
      _localError = null;
    });
    _scheduleAutoFetchModels();
  }

  void _applySelectedFieldChanges() {
    final provider = _selectedProvider;
    if (provider == null) {
      return;
    }
    final priorityText = _priorityController.text.trim();
    final parsedPriority =
        priorityText.isEmpty ? 0 : int.tryParse(priorityText);
    if (parsedPriority == null) {
      _localError = 'Provider priority must be an integer.';
      return;
    }
    final nextAPIKey = _apiKeyController.text.trim();
    provider
      ..label = _labelController.text.trim().isEmpty
          ? provider.id
          : _labelController.text.trim()
      ..type = _selectedType.trim()
      ..baseUrl = _baseUrlController.text.trim()
      ..apiKey = nextAPIKey
      ..openAIAPI = _selectedOpenAIAPI.trim()
      ..toolCallParser = _selectedToolCallParser.trim()
      ..auth = _selectedAuth.trim()
      ..conversationDisplay =
          _normalizeProviderConversationDisplay(_selectedConversationDisplay)
      ..enabled = _selectedEnabled
      ..local = _selectedLocal
      ..priority = parsedPriority;
    if (nextAPIKey.isNotEmpty) {
      provider.configured = true;
      provider.secretConfigured = true;
    }
    _localError = null;
  }

  Future<void> _save() async {
    _applySelectedFieldChanges();
    if (_localError != null) {
      _setProviderState(() {});
      return;
    }
    final activeRuntime = widget.settings.activeRuntime;
    final providers = <String, dynamic>{};
    for (final provider in _providers) {
      if (!provider.shouldPersist) {
        continue;
      }
      providers[provider.id] = provider.toJson();
    }
    final models = <String, dynamic>{};
    for (final model in _models) {
      if (model.model.trim().isEmpty || model.providerId.trim().isEmpty) {
        continue;
      }
      models[model.id] = model.toJson();
    }
    await widget.onSave(
      providers,
      models,
      _mergeAgentModelRouting(
        existing: widget.settings.agentModelRouting,
        drafts: _roleDrafts,
      ),
      activeRuntime,
    );
    if (!mounted) {
      return;
    }
    _setProviderState(() {
      _dirty = false;
      _apiKeyController.clear();
    });
  }

  void _removeProvider(_ProviderDraft provider) {
    final removedProviderId = provider.id;
    final removedModelIds = _models
        .where((model) => model.providerId == removedProviderId)
        .map((model) => model.id)
        .toSet();
    _setProviderState(() {
      _providers.removeWhere((entry) => entry.id == removedProviderId);
      _models.removeWhere((model) => model.providerId == removedProviderId);
      if (removedModelIds.isNotEmpty) {
        for (final role in _roleDrafts) {
          role.modelEntryIds.removeWhere(removedModelIds.contains);
        }
      }
      if (_selectedProviderId == removedProviderId) {
        _selectedProviderId = _providers.isEmpty ? '' : _providers.first.id;
        _loadSelectedProviderIntoFields();
      }
      _dirty = true;
      _localError = null;
    });
  }

  void _markDirty() {
    if (!_dirty) {
      _setProviderState(() => _dirty = true);
    }
  }
}
